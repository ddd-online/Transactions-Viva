package stock

import (
	"context"
	"strings"

	"github.com/vivaui/viva/ui"

	"transactions/internal/domain"
)

// positionsNameRequest / positionsNameResult are one 股票代码 → 名称 lookup.
// Mode names the dialog that asked, so a 委托 and a 观察 never share an answer.
type positionsNameRequest struct {
	Key  string
	Code string
	Mode string
}

type positionsNameResult struct {
	Code   string
	Name   string
	Mode   string
	Failed bool
}

// namePair is the 股票代码 / 股票名称 pair both dialogs edit: a typed code asks
// the quote source for the name, a typed name asks it for the code, an answer
// fills only the side the person did not write, and each spelling is asked
// about once. A field the person typed always wins; closing the dialog drops
// answers still in flight.
type namePair struct {
	feed *quoteFeed
	// mode names the dialog in the request key: "trade" or "watch".
	mode string

	open bool
	code string
	name string

	// autoName and autoCode are the values an answer wrote, so "the person
	// typed this" is the difference between a field and its auto value.
	autoName string
	autoCode string

	nameEffect *ui.EffectState[positionsNameResult, positionsNameRequest]
	nameKey    string
	nameDone   string

	search     *ui.EffectState[nameSearchResult, string]
	searchKey  string
	searchDone string
}

// newNamePair returns the pair for one dialog over the section's quote feed.
func newNamePair(feed *quoteFeed, mode string) *namePair {
	pair := &namePair{feed: feed, mode: mode}
	pair.nameEffect = ui.NewEffectKeyed(
		func(ctx context.Context, request positionsNameRequest) (positionsNameResult, error) {
			result := positionsNameResult{Code: request.Code, Mode: request.Mode}
			if !feed.available() {
				result.Failed = true
				return result, nil
			}
			name, err := feed.name(ctx, request.Code)
			if err != nil {
				result.Failed = true
				return result, nil
			}
			result.Name = strings.TrimSpace(name)
			return result, nil
		}).Sequential()
	pair.search = feed.newNameSearchEffect()
	return pair
}

// begin clears the pair for a dialog that just opened.
func (p *namePair) begin() {
	p.open, p.code, p.name = true, "", ""
	p.autoName, p.autoCode = "", ""
	p.nameKey, p.nameDone = "", ""
	p.searchKey, p.searchDone = "", ""
}

// end marks the dialog closed: an answer that arrives afterwards is dropped
// instead of filling a field of the next one.
func (p *namePair) end() { p.open = false }

// fill seeds both fields from a stock the dialog already knows.
func (p *namePair) fill(code, name string) {
	p.code, p.name = code, name
	p.autoName, p.autoCode = "", ""
}

// forget makes the next paint look the pair up again, after the data behind the
// dialog changed. The fields keep what they show.
func (p *namePair) forget() {
	p.nameKey, p.nameDone = "", ""
	p.searchKey, p.searchDone = "", ""
}

// TypedCode records that the person wrote the 股票代码: an auto-filled name
// belonged to the old code and goes away with it.
func (p *namePair) TypedCode() {
	p.autoCode = ""
	if p.autoName != "" && p.name == p.autoName {
		p.name = ""
	}
	p.autoName = ""
	p.nameKey, p.nameDone = "", ""
}

// TypedName records that the person wrote the 股票名称: it is theirs, so no
// answer fills over it.
func (p *namePair) TypedName() { p.autoName = "" }

// ensure runs both directions for this paint, after the dialog decides the pair
// is the one being edited.
func (p *namePair) ensure(c ui.C) {
	if !p.open {
		return
	}
	p.ensureName(c)
	p.ensureCode(c)
}

// ensureName fills the name of a code just typed, once per code, and never over
// a name the person wrote.
func (p *namePair) ensureName(c ui.C) {
	if p.name != "" && p.name != p.autoName {
		return
	}
	code := strings.TrimSpace(p.code)
	if !domain.IsValidStockCode(code) {
		return
	}
	if p.nameKey != code {
		p.nameKey, p.nameDone = code, ""
	}
	if p.nameDone == p.nameKey {
		return
	}
	ui.Effect(c, p.nameEffect, positionsNameRequest{
		Key: p.mode + "|" + code, Code: code, Mode: p.mode,
	})
	result, _, ok := p.nameEffect.Take()
	if !ok {
		return
	}
	p.nameDone = p.nameKey
	if result.Failed || result.Name == "" {
		return
	}
	if !p.open || strings.TrimSpace(p.code) != result.Code {
		return
	}
	if p.name != "" && p.name != p.autoName {
		return
	}
	p.name = result.Name
	p.autoName = result.Name
}

// ensureCode is ensureName's other direction: a typed 股票名称 fills the
// 股票代码, so a stock can be recorded from the name alone. It only fills a
// code nobody wrote by hand, answers each spelling once, and leaves the name
// exactly as typed — rewriting it would fight whoever is still typing.
func (p *namePair) ensureCode(c ui.C) {
	name := strings.TrimSpace(p.name)
	if name == "" || name == p.autoName || !stockNameQuery(name) {
		return
	}
	if p.code != "" && p.code != p.autoCode {
		return
	}
	if p.searchKey != name {
		p.searchKey, p.searchDone = name, ""
	}
	if p.searchDone == p.searchKey {
		return
	}
	ui.Effect(c, p.search, name)
	result, _, ok := p.search.Take()
	if !ok {
		return
	}
	p.searchDone = p.searchKey
	if result.Failed || len(result.Matches) == 0 || !p.open {
		return
	}
	if strings.TrimSpace(p.name) != name {
		return
	}
	if p.code != "" && p.code != p.autoCode {
		return
	}
	code := result.Matches[0].Code
	p.code, p.autoCode = code, code
	// The name is already known; asking the source for it again would spend a
	// request and could only overwrite what the person typed.
	p.nameKey, p.nameDone = code, code
}
