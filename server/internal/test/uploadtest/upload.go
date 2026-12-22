package uploadtest

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"

	"github.com/gogf/gf/v2/test/gtest"
)

func File(t *gtest.T, name string, content []byte) *multipart.FileHeader {
	body := bytes.NewBuffer(nil)
	w := multipart.NewWriter(body)
	part, err := w.CreateFormFile("file", name)
	t.AssertNil(err)
	_, err = part.Write(content)
	t.AssertNil(err)
	t.AssertNil(w.Close())

	req := httptest.NewRequest("POST", "/upload", body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	t.AssertNil(req.ParseMultipartForm(int64(len(content) + 1024)))
	return req.MultipartForm.File["file"][0]
}
