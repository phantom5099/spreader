package captcha

import "testing"

func TestRandIntHonorsInclusiveLimit(t *testing.T) {
	for i := 0; i < 1000; i++ {
		got, err := randInt(99)
		if err != nil {
			t.Fatalf("randInt: %v", err)
		}
		if got < 0 || got > 99 {
			t.Fatalf("randInt = %d, want range [0, 99]", got)
		}
	}
}
