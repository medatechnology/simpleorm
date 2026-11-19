package postgres

import (
	"fmt"
	"strings"
)

// convertToPostgreSQLPlaceholders binds portable ? parameters while preserving
// quoted SQL and comments. Escape a literal PostgreSQL ? operator as ??.
// Native $N statements are left unchanged; mixing parameter styles is unsupported.
func convertToPostgreSQLPlaceholders(query string) string {
	var out strings.Builder
	index := 1
	native := false
	for i := 0; i < len(query); {
		switch {
		case query[i] == '\'' || query[i] == '"':
			quote := query[i]
			start := i
			i++
			escape := quote == '\'' && start > 0 && (query[start-1] == 'E' || query[start-1] == 'e') &&
				(start == 1 || !isWord(query[start-2]))
			for i < len(query) {
				if escape && query[i] == '\\' {
					i++
					if i < len(query) {
						i++
					}
					continue
				}
				if query[i] == quote {
					i++
					if i < len(query) && query[i] == quote {
						i++
						continue
					}
					break
				}
				i++
			}
			out.WriteString(query[start:i])
		case strings.HasPrefix(query[i:], "--"):
			end := strings.IndexByte(query[i:], '\n')
			if end < 0 {
				end = len(query) - i
			}
			out.WriteString(query[i : i+end])
			i += end
		case strings.HasPrefix(query[i:], "/*"):
			start := i
			i += 2
			depth := 1
			for i < len(query) && depth > 0 {
				if strings.HasPrefix(query[i:], "/*") {
					depth++
					i += 2
				} else if strings.HasPrefix(query[i:], "*/") {
					depth--
					i += 2
				} else {
					i++
				}
			}
			out.WriteString(query[start:i])
		case query[i] == '$':
			if i+1 < len(query) && query[i+1] >= '0' && query[i+1] <= '9' {
				native = true
			}
			end := i + 1
			for end < len(query) && isWord(query[end]) {
				end++
			}
			if end < len(query) && query[end] == '$' && (end == i+1 || query[i+1] < '0' || query[i+1] > '9') {
				tag := query[i : end+1]
				closeAt := strings.Index(query[end+1:], tag)
				if closeAt >= 0 {
					closeAt += end + 1 + len(tag)
					out.WriteString(query[i:closeAt])
					i = closeAt
					continue
				}
			}
			out.WriteByte(query[i])
			i++
		case query[i] == '?':
			if i+1 < len(query) && query[i+1] == '?' {
				out.WriteByte('?')
				i += 2
			} else {
				fmt.Fprintf(&out, "$%d", index)
				index++
				i++
			}
		default:
			out.WriteByte(query[i])
			i++
		}
	}
	if native {
		return query
	}
	return out.String()
}

func isWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}
