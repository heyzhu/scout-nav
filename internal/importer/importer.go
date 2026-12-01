package importer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"time"

	nethtml "golang.org/x/net/html"

	"scout-nav/internal/store"
)

type Item struct {
	FolderPath []string `json:"folder_path"`
	Title      string   `json:"title"`
	URL        string   `json:"url"`
}

type Group struct {
	Path  []string
	Items []Item
}

type Backup struct {
	Version    int              `json:"version"`
	ExportedAt string           `json:"exported_at,omitempty"`
	Categories []store.Category `json:"categories"`
	Bookmarks  []store.Bookmark `json:"bookmarks"`
}

func ParseHTML(data []byte) ([]Group, error) {
	doc, err := nethtml.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	groups := []Group{}
	index := map[string]int{}
	skip := map[*nethtml.Node]bool{}
	var walk func(n *nethtml.Node, stack []string)
	add := func(n *nethtml.Node, stack []string) {
		href := attr(n, "href")
		if href == "" {
			return
		}
		title := textContent(n)
		if title == "" {
			title = href
		}
		key := strings.Join(stack, " / ")
		i, ok := index[key]
		if !ok {
			i = len(groups)
			index[key] = i
			groups = append(groups, Group{Path: append([]string{}, stack...)})
		}
		groups[i].Items = append(groups[i].Items, Item{FolderPath: append([]string{}, stack...), Title: title, URL: href})
	}
	walk = func(n *nethtml.Node, stack []string) {
		if n.Type == nethtml.ElementNode {
			switch strings.ToLower(n.Data) {
			case "a":
				add(n, stack)
			case "h3":
				name := textContent(n)
				if name != "" {
					next := append(append([]string{}, stack...), name)
					for sib := n.NextSibling; sib != nil; sib = sib.NextSibling {
						if sib.Type != nethtml.ElementNode {
							continue
						}
						if strings.EqualFold(sib.Data, "dl") {
							skip[sib] = true
							walk(sib, next)
							break
						}
						if strings.EqualFold(sib.Data, "h3") {
							break
						}
					}
					return
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if skip[c] {
				continue
			}
			walk(c, stack)
		}
	}
	walk(doc, nil)
	return groups, nil
}

func attr(n *nethtml.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

func textContent(n *nethtml.Node) string {
	var b strings.Builder
	var rec func(*nethtml.Node)
	rec = func(x *nethtml.Node) {
		if x.Type == nethtml.TextNode {
			b.WriteString(x.Data)
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			rec(c)
		}
	}
	rec(n)
	return strings.TrimSpace(b.String())
}

func ParseJSON(data []byte) (*Backup, error) {
	var b Backup
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, err
	}
	if len(b.Categories) == 0 && len(b.Bookmarks) == 0 {
		return nil, fmt.Errorf("备份文件不含分类或书签")
	}
	return &b, nil
}

func RenderHTML(cats []store.Category, marks []store.Bookmark) []byte {
	var b strings.Builder
	b.WriteString("<!DOCTYPE NETSCAPE-Bookmark-file-1>\n")
	b.WriteString(`<META HTTP-EQUIV="Content-Type" CONTENT="text/html; charset=UTF-8">` + "\n")
	b.WriteString("<TITLE>Scout Nav Bookmarks</TITLE>\n<H1>Bookmarks</H1>\n<DL><p>\n")
	byCat := map[int64][]store.Bookmark{}
	for _, m := range marks {
		byCat[m.CategoryID] = append(byCat[m.CategoryID], m)
	}
	now := fmt.Sprint(time.Now().Unix())
	for _, c := range cats {
		b.WriteString(`<DT><H3 ADD_DATE="` + now + `">` + html.EscapeString(c.Name) + "</H3>\n<DL><p>\n")
		for _, m := range byCat[c.ID] {
			b.WriteString(`<DT><A HREF="` + html.EscapeString(m.URL) + `" ADD_DATE="` + now + `">` + html.EscapeString(m.Title) + "</A>\n")
		}
		b.WriteString("</DL><p>\n")
	}
	b.WriteString("</DL><p>\n")
	return []byte(b.String())
}
