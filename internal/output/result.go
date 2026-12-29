package output

import "github.com/jiseop121/pbdash/internal/pocketbase"

type Result struct {
	Text     string               `json:"-"`
	Data     any                  `json:"data"`
	Meta     *pocketbase.PageMeta `json:"meta"`
	Warnings []string             `json:"warnings,omitempty"`
}
