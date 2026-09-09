package directory

import (
	"context"
	"crypto"
	"crypto/md5" // Moka People specifies MD5withRSA for its read API signatures.
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const mokaBase = "https://api.mokahr.com/api-platform/hcm/oapi/"

func mokaQuery(cfg Config, apiCode string) (url.Values, error) {
	var raw [4]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, ErrUnavailable
	}
	q := url.Values{"apiCode": {apiCode}, "entCode": {cfg.CorpID}, "nonce": {hex.EncodeToString(raw[:])}, "timestamp": {strconv.FormatInt(time.Now().UnixMilli(), 10)}}
	// Sign original sorted values, then URL-encode for transport (vendor protocol).
	keys := make([]string, 0, len(q))
	for key := range q {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := []string{}
	for _, key := range keys {
		parts = append(parts, key+"="+q.Get(key))
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(cfg.DirectorySecret))
	if err != nil {
		return nil, ErrUnavailable
	}
	hash := md5.Sum([]byte(strings.Join(parts, "&")))
	sign, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.MD5, hash[:])
	if err != nil {
		return nil, ErrUnavailable
	}
	q.Set("sign", base64.StdEncoding.EncodeToString(sign))
	return q, nil
}
func (p *enterpriseProvider) mokaList(ctx context.Context, path, apiCode string) ([]object, error) {
	rows := []object{}
	total := -1
	for page := 1; page <= MaxObjects/200+1; page++ {
		// The published limit is 60 calls/minute per enterprise. No rapid retries on 429.
		if page > 1 {
			timer := time.NewTimer(time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ErrUnavailable
			case <-timer.C:
			}
		}
		q, err := mokaQuery(p.cfg, apiCode)
		if err != nil {
			return nil, err
		}
		var v object
		_, err = p.request(ctx, "POST", mokaBase+path+"?"+q.Encode(), http.Header{"Authorization": {"Basic " + base64.StdEncoding.EncodeToString([]byte(p.cfg.Secret+":"))}},
			object{"pageSize": 200, "pageNum": page}, &v)
		if err != nil || integer(v["code"]) != 200 {
			return nil, ErrUnavailable
		}
		data := obj(v["data"])
		n, err := strconv.Atoi(str(data["total"]))
		if err != nil || n < 0 || n > MaxObjects || !listPayload(data, "list") {
			return nil, ErrIncomplete
		}
		if total < 0 {
			total = n
		} else if total != n {
			return nil, ErrIncomplete
		}
		for _, v := range array(data["list"]) {
			rows = append(rows, obj(v))
		}
		if len(rows) == total {
			return rows, nil
		}
		if len(rows) > total || len(array(data["list"])) == 0 {
			return nil, ErrIncomplete
		}
	}
	return nil, ErrIncomplete
}
func (p *enterpriseProvider) mokaSnapshot(ctx context.Context) (Snapshot, error) {
	s := Snapshot{}
	depts, err := p.mokaList(ctx, "v1/org/department/batchData", p.cfg.AgentID)
	if err != nil {
		return s, err
	}
	for _, d := range depts {
		state := str(d["have_used"])
		if state != "0" && state != "1" {
			return s, ErrIncomplete
		}
		parent := str(obj(d["superior_dept"])["id"])
		if parent == "null" || parent == "0" {
			parent = ""
		}
		s.Departments = append(s.Departments, Department{ID: str(d["node_uid"]), ParentID: parent, Name: str(d["dept_sample_name"]), Sort: integer(d["tree_order"]), Disabled: state == "0"})
	}
	rows, err := p.mokaList(ctx, "v3/batch/data", p.cfg.AppID)
	if err != nil {
		return s, err
	}
	for _, v := range rows {
		if str(v["employee_status"]) == "" {
			return s, ErrIncomplete
		}
		u := User{ID: str(v["uuid"]), Username: firstNonempty(str(v["employee_no"]), str(v["uuid"])), Name: str(v["realname"]), Email: str(v["office_email"]),
			Phone: firstNonempty(str(v["telephone"]), str(obj(v["telephone"])["value"])), Active: str(v["employee_status"]) == "在职"}
		if id := str(v["department_id"]); id != "" && id != "0" {
			u.DepartmentIDs = []string{id}
		}
		// Persist only employee identification/contact and department fields, not the full HR payload.
		s.Users = append(s.Users, u)
	}
	return s, nil
}
