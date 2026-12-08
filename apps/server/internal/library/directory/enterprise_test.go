package directory

import (
	"context"
	"crypto"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func enterpriseConfig(kind string) Config {
	return Config{Kind: kind, Organization: &OrganizationConfig{Mode: "independent", Mappings: []OrganizationMapping{}}, AppID: "client", Secret: "secret", CorpID: "directory", AgentID: "departments", RedirectURL: "https://vogo.example/auth/identity-callback"}
}

var enterpriseKeyOnce sync.Once
var enterpriseKey *rsa.PrivateKey

func testEnterpriseKey(t *testing.T) (*rsa.PrivateKey, string) {
	t.Helper()
	enterpriseKeyOnce.Do(func() { enterpriseKey, _ = rsa.GenerateKey(rand.Reader, 2048) })
	if enterpriseKey == nil {
		t.Fatal("test RSA key generation failed")
	}
	return enterpriseKey, string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(enterpriseKey)}))
}

func enterpriseMock(t *testing.T, kind string, handler func(*http.Request) any) *enterpriseProvider {
	t.Helper()
	_, key := testEnterpriseKey(t)
	c := enterpriseConfig(kind)
	c.IssuerURL = "https://id.example"
	c.DirectorySecret = "directory-secret"
	if kind == "keycloak" {
		c.IssuerURL += "/realms/company"
		c.DirectoryAppID = "reader"
	}
	if kind == "entra" {
		c.CorpID = "abcdef01-0000-0000-0000-000000000000"
	}
	if kind == "google_workspace" {
		c.CorpID = "C01234567"
		c.DirectoryUser = "admin@example.com"
		raw, _ := json.Marshal(object{"type": "service_account", "client_email": "reader@example.iam.gserviceaccount.com", "private_key": key, "token_uri": googleTokenURL})
		c.DirectorySecret = string(raw)
	}
	if kind == "moka" {
		c.DirectorySecret = key
	}
	if kind == "beisen" {
		c.RootIDs = []string{"100"}
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	p, err := newEnterprise(c)
	if err != nil {
		t.Fatal(err)
	}
	p.client.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" {
			t.Fatal("insecure transport")
		}
		value := handler(r)
		if response, ok := value.(*http.Response); ok {
			return response, nil
		}
		raw, err := json.Marshal(value)
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(raw)))}, err
	})
	return p
}

func testJWKS(t *testing.T) object {
	key, _ := testEnterpriseKey(t)
	return object{"keys": []object{{"kid": "current", "kty": "RSA", "alg": "RS256", "use": "sig", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": "AQAB"}}}
}
func signedEnterpriseToken(t *testing.T, claims jwt.MapClaims) string {
	key, _ := testEnterpriseKey(t)
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = "current"
	raw, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestEnterpriseOIDCRejectsInvalidIdentityTokens(t *testing.T) {
	p := enterpriseMock(t, "okta", func(*http.Request) any { return testJWKS(t) })
	m := &oidcMetadata{Issuer: p.cfg.issuer(), JWKSURI: p.cfg.issuer() + "/keys"}
	for _, name := range []string{"valid", "nonce", "issuer", "audience", "expiry", "missing-expiry", "missing-issued", "future-issued", "missing-subject", "multi-audience", "wrong-azp", "signature"} {
		t.Run(name, func(t *testing.T) {
			claims := jwt.MapClaims{"iss": m.Issuer, "sub": "stable", "aud": p.cfg.AppID, "exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix(), "nonce": "expected"}
			switch name {
			case "nonce":
				claims["nonce"] = "another-browser"
			case "issuer":
				claims["iss"] = "https://other.example"
			case "audience":
				claims["aud"] = "other-client"
			case "expiry":
				claims["exp"] = time.Now().Add(-time.Minute).Unix()
			case "missing-expiry":
				delete(claims, "exp")
			case "missing-issued":
				delete(claims, "iat")
			case "future-issued":
				claims["iat"] = time.Now().Add(time.Hour).Unix()
			case "missing-subject":
				delete(claims, "sub")
			case "multi-audience":
				claims["aud"] = []string{p.cfg.AppID, "other"}
			case "wrong-azp":
				claims["azp"] = "other"
			}
			raw := signedEnterpriseToken(t, claims)
			if name == "signature" {
				parts := strings.Split(raw, ".")
				parts[2] = base64.RawURLEncoding.EncodeToString(make([]byte, 256))
				raw = strings.Join(parts, ".")
			}
			_, err := p.verifyIDToken(context.Background(), m, raw, "expected")
			if (err == nil) != (name == "valid") {
				t.Fatalf("unexpected token result: %v", err)
			}
		})
	}
	hs, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": "stable"}).SignedString([]byte("secret"))
	if _, err := p.verifyIDToken(context.Background(), m, hs, "expected"); err == nil {
		t.Fatal("algorithm confusion accepted")
	}
}

func TestEnterpriseOIDCFlowAndDirectoryIdentity(t *testing.T) {
	state, browser := strings.Repeat("a", 64), strings.Repeat("b", 64)
	verifier, nonce := FlowSecrets(state, browser)
	if v, n := FlowSecrets(state, strings.Repeat("c", 64)); v == verifier || n == nonce || verifier == nonce {
		t.Fatal("browser/nonce not separated")
	}
	if v, _ := FlowSecrets("bad", browser); v != "" {
		t.Fatal("invalid state accepted")
	}
	for _, kind := range []string{"okta", "authing", "entra", "google_workspace", "keycloak"} {
		t.Run(kind, func(t *testing.T) {
			var p *enterpriseProvider
			directoryRead := false
			p = enterpriseMock(t, kind, func(r *http.Request) any {
				issuer := p.cfg.issuer()
				switch {
				case strings.HasSuffix(r.URL.Path, "/.well-known/openid-configuration"):
					return object{"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys", "response_types_supported": []string{"code"}, "token_endpoint_auth_methods_supported": []string{"client_secret_post"}}
				case r.URL.String() == issuer+"/token":
					r.ParseForm()
					if r.Form.Get("code_verifier") != verifier || r.Form.Get("client_secret") != p.cfg.Secret || r.Form.Get("redirect_uri") != p.cfg.RedirectURL {
						t.Fatal("token exchange missing binding")
					}
					claims := jwt.MapClaims{"iss": issuer, "sub": "stable", "aud": p.cfg.AppID, "iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(), "nonce": nonce}
					if kind == "entra" {
						claims["sub"] = "pairwise-subject"
						claims["oid"] = "stable"
						claims["tid"] = p.cfg.CorpID
					}
					return object{"id_token": signedEnterpriseToken(t, claims)}
				case r.URL.String() == issuer+"/keys":
					return testJWKS(t)
				default:
					directoryRead = true
					return enterpriseDirectoryFixture(t, kind, r)
				}
			})
			p.token = "read-token"
			location, err := p.authorization(context.Background(), state, browser)
			if err != nil {
				t.Fatal(err)
			}
			u, _ := url.Parse(location)
			challenge := sha256.Sum256([]byte(verifier))
			if u.Query().Get("state") != state || u.Query().Get("nonce") != nonce || u.Query().Get("code_challenge_method") != "S256" || u.Query().Get("code_challenge") != base64.RawURLEncoding.EncodeToString(challenge[:]) {
				t.Fatal("authorization missing state/PKCE/nonce")
			}
			user, err := p.exchangeAuthorization(context.Background(), "one-use-code", state, browser)
			if err != nil || user.ID != "stable" || !user.Active || !directoryRead || !slices.Contains(user.Groups, "staff") {
				t.Fatalf("directory identity mismatch: %+v %v", user, err)
			}
			if _, err := p.Exchange(context.Background(), "code"); err == nil {
				t.Fatal("unbound exchange allowed")
			}
		})
	}
}

// Fixtures follow each vendor's resource shapes; the same employee is read both
// through synchronization and through login's live status/membership lookup.
func enterpriseDirectoryFixture(t *testing.T, kind string, r *http.Request) any {
	t.Helper()
	path := r.URL.Path
	list := func(key string, rows ...object) object { return object{"kind": "admin#directory", key: rows} }
	authing := func(rows ...object) object {
		if rows == nil {
			rows = []object{}
		}
		return object{"statusCode": 200, "data": object{"totalCount": len(rows), "list": rows}}
	}
	switch kind {
	case "okta":
		user := object{"id": "stable", "status": "ACTIVE", "profile": object{"login": "employee", "firstName": "员工"}}
		switch path {
		case "/api/v1/users":
			return []object{user}
		case "/api/v1/users/stable":
			return user
		case "/api/v1/groups", "/api/v1/users/stable/groups":
			return []object{{"id": "staff"}}
		case "/api/v1/groups/staff/users":
			return []object{user}
		}
	case "keycloak":
		user := object{"id": "stable", "enabled": true, "username": "employee"}
		switch strings.TrimPrefix(path, "/admin/realms/company") {
		case "/users":
			return []object{user}
		case "/users/stable":
			return user
		case "/groups":
			return []object{{"id": "parent"}}
		case "/groups/parent/children", "/users/stable/groups":
			return []object{{"id": "staff"}}
		case "/groups/staff/members":
			return []object{user}
		case "/groups/parent/members", "/groups/staff/children":
			return []object{}
		}
	case "entra":
		user := object{"id": "stable", "accountEnabled": true, "userPrincipalName": "employee@example.com", "displayName": "员工", "department": "研发"}
		switch path {
		case "/v1.0/users":
			return list("value", user)
		case "/v1.0/users/stable":
			return user
		case "/v1.0/groups", "/v1.0/users/stable/transitiveMemberOf/microsoft.graph.group":
			return list("value", object{"id": "staff"})
		case "/v1.0/groups/staff/transitiveMembers/microsoft.graph.user":
			return list("value", object{"id": "stable"})
		}
	case "google_workspace":
		user := object{"id": "stable", "primaryEmail": "employee@example.com", "customerId": "C01234567", "suspended": false, "orgUnitPath": "/Engineering", "name": object{"fullName": "员工"}}
		switch strings.TrimPrefix(path, "/admin/directory/v1/") {
		case "users":
			return list("users", user)
		case "users/stable":
			return user
		case "customer/C01234567/orgunits":
			return list("organizationUnits", object{"orgUnitId": "team", "orgUnitPath": "/Engineering", "parentOrgUnitPath": "/", "name": "研发"})
		case "groups":
			return list("groups", object{"id": "staff"})
		case "groups/staff/members":
			return list("members", object{"id": "stable", "type": "USER"})
		}
	case "authing":
		user := object{"userId": "stable", "username": "employee", "name": "员工", "status": "Activated", "departmentIds": []string{"team"}}
		switch strings.TrimPrefix(path, "/api/v3/") {
		case "list-users":
			return authing(user)
		case "get-user":
			return object{"statusCode": 200, "data": user}
		case "list-organizations":
			return authing(object{"organizationCode": "org", "departmentId": "root", "organizationName": "总部"})
		case "list-children-departments":
			if r.URL.Query().Get("departmentId") == "root" {
				return authing(object{"departmentId": "team", "parentDepartmentId": "root", "name": "研发"})
			}
			return authing()
		case "list-groups", "get-user-groups":
			return authing(object{"code": "staff"})
		case "list-group-members":
			return authing(object{"userId": "stable"})
		}
	}
	t.Fatalf("unexpected %s request %s", kind, path)
	return nil
}

func TestEnterpriseDirectorySnapshots(t *testing.T) {
	for _, kind := range []string{"okta", "keycloak", "entra", "google_workspace", "authing"} {
		t.Run(kind, func(t *testing.T) {
			p := enterpriseMock(t, kind, func(r *http.Request) any { return enterpriseDirectoryFixture(t, kind, r) })
			p.token = "read-token"
			snap, err := p.Snapshot(context.Background())
			if err != nil || len(snap.Users) != 1 || snap.Users[0].ID != "stable" || !slices.Contains(snap.Users[0].Groups, "staff") {
				t.Fatalf("invalid snapshot %+v %v", snap, err)
			}
			if (kind == "okta" || kind == "keycloak") && len(snap.Departments) != 0 {
				t.Fatal("groups invented departments")
			}
			if kind == "entra" && (len(snap.Departments) != 1 || snap.Departments[0].ParentID != "") {
				t.Fatal("Graph string invented a hierarchy")
			}
			if (kind == "authing" || kind == "google_workspace") && (len(snap.Departments) != 2 || snap.OrderedDepartments()[1].ParentID != "root") {
				t.Fatal("hierarchy lost")
			}
		})
	}
}

func TestEnterpriseDirectoryCredentialsUseSeparateReadFlows(t *testing.T) {
	for _, kind := range []string{"authing", "entra", "google_workspace", "keycloak"} {
		t.Run(kind, func(t *testing.T) {
			var p *enterpriseProvider
			tokens := 0
			p = enterpriseMock(t, kind, func(r *http.Request) any {
				if r.Method == "POST" {
					tokens++
					if kind == "authing" {
						var body object
						json.NewDecoder(r.Body).Decode(&body)
						if body["accessKeyId"] != p.cfg.CorpID || body["accessKeySecret"] != p.cfg.DirectorySecret {
							t.Fatal("Authing management token used login credential")
						}
						return object{"statusCode": 200, "data": object{"access_token": "read-token"}}
					}
					r.ParseForm()
					if kind == "google_workspace" {
						key, _ := testEnterpriseKey(t)
						claims := jwt.MapClaims{}
						_, err := jwt.ParseWithClaims(r.Form.Get("assertion"), claims, func(*jwt.Token) (any, error) { return &key.PublicKey, nil }, jwt.WithValidMethods([]string{"RS256"}), jwt.WithAudience(googleTokenURL), jwt.WithExpirationRequired())
						if err != nil || claims["sub"] != p.cfg.DirectoryUser || r.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
							t.Fatal("Workspace domain delegation assertion invalid")
						}
						scopes := strings.Fields(str(claims["scope"]))
						if len(scopes) != 3 {
							t.Fatal("unexpected Workspace scope")
						}
						for _, scope := range scopes {
							if !strings.HasSuffix(scope, ".readonly") {
								t.Fatal("Workspace requested write access")
							}
						}
					} else {
						if r.Form.Get("grant_type") != "client_credentials" {
							t.Fatal("directory requested interactive token")
						}
						if kind == "keycloak" && (r.Form.Get("client_id") != p.cfg.DirectoryAppID || r.Form.Get("client_secret") != p.cfg.DirectorySecret) {
							t.Fatal("Keycloak used login client for directory")
						}
						if kind == "entra" && (r.Form.Get("scope") != "https://graph.microsoft.com/.default" || r.Form.Get("client_id") != p.cfg.AppID) {
							t.Fatal("Graph application token scope mismatch")
						}
					}
					return object{"access_token": "read-token"}
				}
				want := "Bearer read-token"
				if kind == "authing" {
					want = "read-token"
					if r.Header.Get("X-Authing-Userpool-Id") != p.cfg.CorpID {
						t.Fatal("missing user pool fence")
					}
				}
				if r.Header.Get("Authorization") != want {
					t.Fatal("directory call lacks application token")
				}
				return enterpriseDirectoryFixture(t, kind, r)
			})
			if _, err := p.Snapshot(context.Background()); err != nil {
				t.Fatal(err)
			}
			if tokens != 1 {
				t.Fatal("directory credential was not reused within one bounded read")
			}
		})
	}
}

func TestEnterpriseRejectsIncompletePagesAndCredentialRedirects(t *testing.T) {
	for _, kind := range []string{"okta", "entra", "keycloak", "google_workspace", "authing"} {
		t.Run(kind, func(t *testing.T) {
			calls := 0
			p := enterpriseMock(t, kind, func(r *http.Request) any {
				calls++
				if calls > 2 {
					t.Fatal("pagination did not stop")
				}
				switch kind {
				case "okta":
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`[]`)), Header: http.Header{"Link": {`<https://attacker.example/api/v1/users>; rel="next"`}}}
				case "entra":
					return object{"value": []object{}, "@odata.nextLink": "https://graph.microsoft.com/v1.0/other"}
				case "keycloak":
					return nil
				case "google_workspace":
					return object{"kind": "admin#directory", "nextPageToken": "repeated"}
				case "authing":
					return object{"statusCode": 200, "data": object{"totalCount": 1, "list": []object{}}}
				}
				return nil
			})
			p.token = "read-token"
			if _, err := p.Snapshot(context.Background()); err == nil {
				t.Fatal("partial directory accepted")
			}
		})
	}
	p := enterpriseMock(t, "okta", func(*http.Request) any {
		return object{"issuer": "https://id.example", "response_types_supported": []string{"code"}, "authorization_endpoint": "https://id.example/auth", "token_endpoint": "https://attacker.example/token", "jwks_uri": "https://id.example/keys"}
	})
	if _, err := p.discover(context.Background()); err == nil {
		t.Fatal("discovery can send secret to another origin")
	}
	p = enterpriseMock(t, "okta", func(*http.Request) any {
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://attacker.example/token"}}, Body: io.NopCloser(strings.NewReader("secret-value"))}
	})
	if _, err := p.discover(context.Background()); err == nil || strings.Contains(err.Error(), "secret-value") {
		t.Fatal("redirect or error body accepted")
	}
}

func TestEnterpriseMokaSignatureAndEmployeeStatus(t *testing.T) {
	key, _ := testEnterpriseKey(t)
	p := enterpriseMock(t, "moka", func(r *http.Request) any {
		q := r.URL.Query()
		sign, _ := base64.StdEncoding.DecodeString(q.Get("sign"))
		plain := "apiCode=" + q.Get("apiCode") + "&entCode=" + q.Get("entCode") + "&nonce=" + q.Get("nonce") + "&timestamp=" + q.Get("timestamp")
		digest := md5.Sum([]byte(plain))
		if rsa.VerifyPKCS1v15(&key.PublicKey, crypto.MD5, digest[:], sign) != nil {
			t.Fatal("Moka signature invalid")
		}
		if r.Header.Get("Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte("secret:")) {
			t.Fatal("Moka Basic key missing colon")
		}
		var body object
		json.NewDecoder(r.Body).Decode(&body)
		if integer(body["pageSize"]) != 200 || integer(body["pageNum"]) != 1 {
			t.Fatal("Moka pagination missing")
		}
		rows := []object{{"node_uid": 100, "dept_sample_name": "总部", "superior_dept": nil, "have_used": 1}, {"node_uid": 200, "dept_sample_name": "历史部门", "superior_dept": object{"id": 100}, "have_used": 0}}
		if strings.Contains(r.URL.Path, "v3/batch/data") {
			rows = []object{{"uuid": "stable", "employee_no": "001", "realname": "员工", "department_id": 100, "employee_status": "在职", "telephone": object{"value": "123"}}, {"uuid": "former", "employee_no": "002", "realname": "离职员工", "department_id": 200, "employee_status": "离职"}}
		}
		return object{"code": 200, "data": object{"total": len(rows), "list": rows}}
	})
	snap, err := p.Snapshot(context.Background())
	if err != nil || len(snap.Users) != 2 || !snap.Users[0].Active || snap.Users[1].Active || snap.Users[0].Phone != "123" {
		t.Fatalf("Moka snapshot invalid %+v %v", snap, err)
	}
	// Status 0 in Moka's unrelated status field is not the have_used switch.
	if !snap.Departments[1].Disabled {
		t.Fatal("disabled HR department re-enabled")
	}
	if _, err := p.User(context.Background(), "stable"); !errors.Is(err, ErrCredentials) {
		t.Fatal("HR source allowed login")
	}
}

func TestEnterpriseBeisenCurrentEmployeesAndScroll(t *testing.T) {
	for _, incomplete := range []bool{false, true} {
		page := 0
		p := enterpriseMock(t, "beisen", func(r *http.Request) any {
			var body object
			json.NewDecoder(r.Body).Decode(&body)
			if r.URL.Path == "/token" {
				if body["app_key"] != "client" || body["app_secret"] != "secret" || body["grant_type"] != "client_credentials" {
					t.Fatal("Beisen credential protocol mismatch")
				}
				return object{"access_token": "read-token"}
			}
			if r.Header.Get("Authorization") != "Bearer read-token" {
				t.Fatal("Beisen missing Bearer")
			}
			if strings.Contains(r.URL.Path, "GetSubOrganizations") {
				if integer(body["level"]) != 1 || body["isWithDeleted"] != false || body["isWithDisable"] != true {
					t.Fatal("Beisen organization traversal incomplete")
				}
				rows := []object{}
				if integer(body["oId"]) == 100 {
					rows = []object{{"oId": 100, "name": "总部", "pOIdOrgAdmin": 0, "status": 1}, {"oId": 200, "name": "历史部门", "pOIdOrgAdmin": 100, "status": 0}}
				}
				return object{"code": "200", "data": rows}
			}
			if body["withDisabled"] != false || body["empStatus"] != nil || body["isGetLatestRecord"] != false || body["includeSubOrg"] != true {
				t.Fatal("Beisen import guessed status codes or future record")
			}
			page++
			if page > 1 && body["scrollId"] != "same-scroll" {
				t.Fatal("Beisen scroll not continued")
			}
			if page > 3 {
				t.Fatal("Beisen endless scroll")
			}
			rows := []object{}
			if page <= 3 && (!incomplete || page == 1) {
				id := string(rune('0' + page))
				rows = []object{{"employeeInfo": object{"userID": id, "name": "员工", "stdIsDeleted": false}, "recordInfo": object{"userID": id, "jobNumber": "employee" + id, "oIdDepartment": 100, "stdIsDeleted": false}}}
			}
			return object{"code": "200", "data": rows, "total": 3, "scrollId": "same-scroll"}
		})
		snap, err := p.Snapshot(context.Background())
		if incomplete {
			if err == nil {
				t.Fatal("short employee scroll accepted")
			}
			continue
		}
		if err != nil || len(snap.Users) != 3 || page != 3 || !snap.Departments[1].Disabled {
			t.Fatalf("Beisen snapshot invalid %+v %v", snap, err)
		}
	}
}

func TestEnterpriseSourceKinds(t *testing.T) {
	// Every advertised source must have a working adapter, not just a UI option.
	for _, kind := range []string{"okta", "authing", "entra", "google_workspace", "keycloak", "moka", "beisen"} {
		t.Run(kind, func(t *testing.T) {
			cfg := enterpriseConfig(kind)
			// Missing vendor-specific settings must be diagnosed, not treated as an unknown brand.
			if err := cfg.Validate(); err != nil && err.Error() == "不支持的身份源类型" {
				t.Fatal(err)
			}
		})
	}
}
