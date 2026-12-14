package money

import "testing"

func TestFormat(t *testing.T) {
	cases := map[int64]string{
		0:        "0c",
		7:        "7c",
		105:      "1s 05c",
		10000:    "1g 00s 00c",
		1234567:  "123g 45s 67c",
		-150:     "-1s 50c",
		99999999: "9999g 99s 99c",
	}
	for in, want := range cases {
		if got := Format(in); got != want {
			t.Errorf("Format(%d) = %q, want %q", in, got, want)
		}
	}
}
