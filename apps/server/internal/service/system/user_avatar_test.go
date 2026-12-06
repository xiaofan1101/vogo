package system

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/testutil/uploadtest"
)

// 头像只收 JPG、PNG、WEBP 图片：按扩展名确定格式，再核对文件内容，不能把其他文件改个扩展名当头像。
func TestValidateUserAvatarUpload(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		png := uploadtest.File(t, "avatar.png", append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...))
		t.AssertNil(validateUserAvatarUpload(png))
		t.Assert(png.Header.Get("Content-Type"), "image/png")

		t.Assert(validateUserAvatarUpload(nil) != nil, true)
		t.Assert(validateUserAvatarUpload(uploadtest.File(t, "avatar.png", []byte("not an image"))) != nil, true)
		t.Assert(validateUserAvatarUpload(uploadtest.File(t, "avatar.gif", []byte("GIF89a"))) != nil, true)
		t.Assert(validateUserAvatarUpload(uploadtest.File(t, "avatar.jpg", make([]byte, userAvatarMaxBytes+1))) != nil, true)
	})
}
