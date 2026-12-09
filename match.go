package main

import (
	"net/url"
	"regexp"
	"strings"
)

type Match struct {
	Params map[string]string
	Rest   string
}

// matchPreactISO mirrors preact-iso's router match (refs/preact-iso/src/router.js)
// and the polyglot-utils Go reference (refs/preact-iso/polyglot-utils/go/preact_iso_url_pattern.go).
func matchPreactISO(urlStr, route string) *Match {
	m := &Match{Params: map[string]string{}}
	urlParts := splitPath(urlStr)
	routeParts := splitPath(route)

	for i := 0; i < max(len(urlParts), len(routeParts)); i++ {
		var seg, param, flag string
		if i < len(routeParts) {
			parts := regexp.MustCompile(`^(:?)(.*?)([+*?]?)$`).FindStringSubmatch(routeParts[i])
			seg, param, flag = parts[1], parts[2], parts[3]
		}
		var val string
		if i < len(urlParts) {
			val = urlParts[i]
		}

		// literal segment match
		if seg == "" && param != "" && param == val {
			continue
		}
		// /foo/* rest match
		if seg == "" && val != "" && flag == "*" {
			m.Rest = "/" + strings.Join(urlParts[i:], "/")
			break
		}
		// mismatch / missing required field
		if seg == "" || (val == "" && flag != "?" && flag != "*") {
			return nil
		}

		rest := flag == "+" || flag == "*"
		if rest {
			dec := make([]string, 0, len(urlParts[i:]))
			for _, p := range urlParts[i:] {
				d, err := url.QueryUnescape(p)
				if err != nil {
					d = p
				}
				dec = append(dec, d)
			}
			m.Params[param] = strings.Join(dec, "/")
			break
		}
		if val != "" {
			d, err := url.QueryUnescape(val)
			if err != nil {
				d = val
			}
			m.Params[param] = d
		} else {
			m.Params[param] = val
		}
	}
	return m
}

func splitPath(s string) []string {
	out := []string{}
	for _, p := range strings.Split(s, "/") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
