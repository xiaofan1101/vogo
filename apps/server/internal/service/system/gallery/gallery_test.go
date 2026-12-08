package gallery

import (
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/testutil/sourcecheck"
	"vogo/internal/testutil/uploadtest"
)

var (
	pngHeader  = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	jpegHeader = []byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00")
	webpHeader = []byte("RIFF\x24\x00\x00\x00WEBPVP8 ")
	gifHeader  = []byte("GIF89a\x01\x00\x01\x00")
)

func TestGalleryAcceptsOnlyRealImagesWithinTheSizeLimit(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, ok := range []struct {
			name    string
			content []byte
		}{{"a.png", pngHeader}, {"b.JPG", jpegHeader}, {"c.jpeg", jpegHeader}, {"d.webp", webpHeader}, {"e.GIF", gifHeader}} {
			t.AssertNil(validateGalleryImageFile(uploadtest.File(t, ok.name, ok.content)))
		}
		for _, bad := range []struct {
			name, content, message string
		}{
			{"fake.gif", string(pngHeader), "内容与扩展名不符"},
			{"a.svg", "<svg xmlns='http://www.w3.org/2000/svg'/>", "只支持"},
			{"fake.png", "<html><script>alert(1)</script></html>", "内容与扩展名不符"},
			{"jpeg-as.png", string(jpegHeader), "内容与扩展名不符"},
		} {
			err := validateGalleryImageFile(uploadtest.File(t, bad.name, []byte(bad.content)))
			t.Assert(err != nil && strings.Contains(err.Error(), bad.message), true)
		}
		big := uploadtest.File(t, "big.png", pngHeader)
		big.Size = galleryImageMaxBytes + 1
		err := validateGalleryImageFile(big)
		t.Assert(err != nil && strings.Contains(err.Error(), "50 MB"), true)
		t.AssertNE(validateGalleryImageFile(nil), nil)
	})
}

// 图库接口自己开事务（transaction:"service"），事务外没有租户 search_path，
// 列表补操作人姓名必须在租户事务里查，否则有图片时查 admin_user 会报错。
func TestGalleryListResolvesOperatorsInsideTheTenantTransaction(t *testing.T) {
	body := sourcecheck.MethodBody(t, sourcecheck.Read(t, "gallery.go"), "List")
	if strings.Contains(body, "audituser.Fill(") || !strings.Contains(body, "audituser.FillTx(ctx, tx,") {
		t.Fatal("gallery list must resolve operator names with audituser.FillTx inside the tenant transaction")
	}
}
