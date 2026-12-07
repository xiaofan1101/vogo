package envelope

import (
	"testing"
	"time"
)

// 主密钥文件名是指纹加生成时间（UTC），例如 3125dc1777fc320b-20261207T002159Z.key。
func TestLocalKeyFileNameCarriesTheGenerationTime(t *testing.T) {
	generatedAt := time.Date(2026, 12, 7, 8, 21, 59, 0, time.FixedZone("CST", 8*60*60))

	name := LocalKeyFileName("3125dc1777fc320b", generatedAt)

	if name != "3125dc1777fc320b-20261207T002159Z.key" {
		t.Fatalf("file name = %q", name)
	}
}

// 生成时间取文件名里的时间和文件修改时间中较早的一个：文件复制到别的服务器时修改时间会变晚，
// 文件名被改成更晚的时间时修改时间仍然可信。
func TestLocalKeyGeneratedAtTakesTheEarlierOfNameAndFileTime(t *testing.T) {
	const fingerprint = "3125dc1777fc320b"
	named := time.Date(2026, 12, 7, 0, 21, 59, 0, time.UTC)
	name := LocalKeyFileName(fingerprint, named)
	cases := map[string]struct {
		name     string
		modified time.Time
		want     time.Time
	}{
		"copied later keeps the name time": {name, named.Add(48 * time.Hour), named},
		"older file time wins":             {name, named.Add(-time.Hour), named.Add(-time.Hour)},
		"name of another key is ignored":   {LocalKeyFileName("4c83eb9afd680a93", named), named.Add(time.Hour), named.Add(time.Hour)},
		"name without a time":              {fingerprint + ".key", named.Add(time.Hour), named.Add(time.Hour)},
		"any other name":                   {"prod-key", named.Add(time.Hour), named.Add(time.Hour)},
	}
	for label, tc := range cases {
		t.Run(label, func(t *testing.T) {
			got := localKeyGeneratedAt(tc.name, fingerprint, tc.modified)

			if !got.Equal(tc.want) || got.Location() != time.UTC {
				t.Fatalf("generated at = %v, want %v in UTC", got, tc.want)
			}
		})
	}
}
