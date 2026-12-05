package web

import "testing"

func TestDecimalText(t *testing.T) {
	t.Parallel()
	const plain = "1234.56"

	tests := []struct {
		lang  lang
		input string
		want  string
		ok    bool
	}{
		{lang: ptBR, input: "1.234,56", want: plain, ok: true},
		{lang: ptBR, input: "1234,56", want: plain, ok: true},
		{lang: ptBR, input: "1.234.567", want: "1234567", ok: true},
		{lang: ptBR, input: "250", want: "250", ok: true},
		{lang: ptBR, input: " -12,5 ", want: "-12.5", ok: true},
		{lang: ptBR, input: plain, ok: false}, // a dot is never a decimal point in pt-BR
		{lang: ptBR, input: "12.5", ok: false},
		{lang: ptBR, input: "1,234,56", ok: false},
		{lang: en, input: "1,234.56", want: plain, ok: true},
		{lang: en, input: plain, want: plain, ok: true},
		{lang: en, input: "-0.5", want: "-0.5", ok: true},
		{lang: en, input: "1234,56", ok: false}, // a comma is never a decimal point in en
		{lang: en, input: "1,2345", ok: false},
		{lang: en, input: "", ok: false},
		{lang: en, input: "R$ 10", ok: false},
		{lang: en, input: "1e3", ok: false},
	}
	for _, tt := range tests {
		t.Run(string(tt.lang)+" "+tt.input, func(t *testing.T) {
			t.Parallel()
			got, ok := decimalText(tt.input, tt.lang)
			if ok != tt.ok || got != tt.want {
				t.Errorf("decimalText(%q, %s) = %q, %v; want %q, %v", tt.input, tt.lang, got, ok, tt.want, tt.ok)
			}
		})
	}
}
