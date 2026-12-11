package domain

import "testing"

func TestOperatoryTypeValues(t *testing.T) {
	cases := []struct {
		got  OperatoryType
		want string
	}{
		{OperatoryTypeGeneral, "general"},
		{OperatoryTypeHygiene, "hygiene"},
		{OperatoryTypeSurgery, "surgery"},
		{OperatoryTypeOrtho, "ortho"},
		{OperatoryTypePediatric, "pediatric"},
		{OperatoryTypeConsultation, "consultation"},
	}
	for _, c := range cases {
		if string(c.got) != c.want {
			t.Errorf("operatory type = %q, want %q", c.got, c.want)
		}
	}
}
