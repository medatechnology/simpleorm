package postgres

import "testing"

func TestBindingPreservesSQLSyntax(t *testing.T) {
	cases := map[string]string{
		"SELECT ?, ?":                        "SELECT $1, $2",
		"SELECT 'it''s ?', \"a?\", ?":        "SELECT 'it''s ?', \"a?\", $1",
		"SELECT ? -- ?\n, ?":                 "SELECT $1 -- ?\n, $2",
		"SELECT /* ? /* ? */ ? */ ?":         "SELECT /* ? /* ? */ ? */ $1",
		"SELECT $$?$$, $body$? ' ?$body$, ?": "SELECT $$?$$, $body$? ' ?$body$, $1",
		"SELECT data ?? 'key' WHERE id = ?":  "SELECT data ? 'key' WHERE id = $1",
		"SELECT data ? $1 WHERE id = $2":     "SELECT data ? $1 WHERE id = $2",
		"SELECT '$1', ?":                     "SELECT '$1', $1",
	}
	for input, expected := range cases {
		if actual := convertToPostgreSQLPlaceholders(input); actual != expected {
			t.Errorf("%q => %q, want %q", input, actual, expected)
		}
	}
}
