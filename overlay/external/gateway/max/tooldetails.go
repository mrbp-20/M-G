//go:build gateway || gateway.max

package max

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync"

	"github.com/EvilFreelancer/coddy-agent/internal/acp"
)

// A tool call is the part of a turn a person watching the chat most wants to
// look at: the command the agent ran and what came back. MAX has no collapsible
// blocks, so a call is a message of its own with one button, and the button
// edits that same message into the command and its output - the closest thing
// to the collapsible call the web shows.
const (
	// callbackActionDetails is the verb carried by a details button.
	callbackActionDetails = "det"
	// detailsButtonText opens a call and collapses it back.
	detailsButtonText = "🔍 Подробности"
	// detailsCollapseText is the way back to the one-line form.
	detailsCollapseText = "Свернуть"
	// detailPageRunes is how much of the output one page holds: a MAX message
	// takes 4000, and the command above the output needs room of its own.
	detailPageRunes = 3500
	// detailTitleRunes is how much of the command the collapsed message shows,
	// so a long one does not fill the chat before it is expanded.
	detailTitleRunes = 220
	// detailCommandRunes is how much of the command the opened call shows: the
	// web prints it whole in a code block, a message has 4000 units for the
	// command and the page of output together.
	detailCommandRunes = 1200
	// detailPageLineRunes is what the "Страница N из M" line is reserved: the
	// page count is known only after the pages are cut, so the room it takes is
	// kept aside before the output is measured (cross-review 06.12.2026).
	detailPageLineRunes = 60
	// detailPageMin is the smallest page worth opening: below it a page is a
	// fragment nobody can read, and a call whose command ate the whole budget
	// still shows something.
	detailPageMin = 400
	// detailKeep is how many calls the store keeps: a chat reads the last few,
	// and a bot that runs for weeks must not grow without a bound.
	detailKeep = 200
	// pageCollapsed is the page value that puts a call back to one line.
	pageCollapsed = -1
)

// toolDetail is one call: what was run and what came back.
type toolDetail struct {
	Title string
	Body  string
	// Command is what the call was made with - the command line of a
	// run_command, the path of a read - which the web shows above the output.
	// MAX reports it in the update that starts the call, and the collapsed
	// message takes it as its name instead of the bare tool name.
	Command string
	// Icon leads the expanded view. Empty means the gear of a tool call; a
	// transcript takes a scroll instead, so a reader can tell the two apart
	// before opening either.
	Icon string
	// ButtonText is what the collapsed message offers. Empty is the details
	// button of a tool call.
	ButtonText string
	// Collapsed replaces the one-line title when the entry is folded back:
	// a transcript folds back into the card that introduced it, not into its
	// own name.
	Collapsed string
	// Fold is how many times the same call came in one turn, kept with the
	// entry rather than written once into the message. An edit that lived only
	// in the chat disappeared the moment the card was opened: opening rebuilds
	// the message from this entry, and the count was not there (02.12.2026).
	Fold string
}

// detailStore keeps the calls a chat may expand, keyed by the token their
// buttons carry. The zero value is ready to use.
type detailStore struct {
	mu    sync.Mutex
	seq   uint64
	order []string
	items map[string]toolDetail
}

// put stores a call and returns the token its button carries.
func (s *detailStore) put(d toolDetail) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.items == nil {
		s.items = make(map[string]toolDetail)
	}
	s.seq++
	token := "d" + strconv.FormatUint(s.seq, 36)
	s.items[token] = d
	s.order = append(s.order, token)
	for len(s.order) > detailKeep {
		drop := s.order[0]
		s.order = s.order[1:]
		delete(s.items, drop)
	}

	return token
}

// setBody puts what a call returned into the stored entry. A call whose token
// has already been dropped is left alone: its button is stale by then, and a
// press on it says so.
func (s *detailStore) setBody(token, body string) {
	if token == "" || body == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.items[token]
	if !ok {
		return
	}
	d.Body = body
	s.items[token] = d
}

// get returns the stored call.
func (s *detailStore) get(token string) (toolDetail, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.items[token]

	return d, ok
}

// setFold keeps how many times the call came in this turn and answers with the
// entry as it now reads. The count belongs to the entry: the message is rebuilt
// from it on every press, so a count written only into the message was gone
// after the first «Подробности».
func (s *detailStore) setFold(token, note string) (toolDetail, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.items[token]
	if !ok {
		return toolDetail{}, false
	}
	d.Fold = note
	s.items[token] = d

	return d, true
}

// setCommand puts what a call was made with into the stored entry, and reports
// whether the entry took it: the call reports its arguments once, and a second
// report must not rename a message that already stands in the chat.
func (s *detailStore) setCommand(token, command string) bool {
	command = strings.TrimSpace(command)
	if token == "" || command == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.items[token]
	if !ok || strings.TrimSpace(d.Command) != "" {
		return false
	}
	d.Command = command
	s.items[token] = d

	return true
}

// setTitle names a call again, and reports whether the entry changed: the
// platform reports one call twice - as it starts and with what it was made with
// - and the later report must rename the card standing in the chat instead of
// adding a second one above it (02.12.2026: every command arrived as «⚙️
// browser» with the command below it).
func (s *detailStore) setTitle(token, title string) bool {
	title = strings.TrimSpace(title)
	if token == "" || title == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.items[token]
	if !ok || strings.TrimSpace(d.Title) == title {
		return false
	}
	d.Title = title
	s.items[token] = d

	return true
}

// detailPages cuts a call's output into pages that each fit one message,
// preferring to end a page on a line break so a line is not split in two.
// detailsHead is what stands above the output of an opened call: the call's one
// line, the repeat count when there is one, and the command in full when the
// one-line title had to shorten it. The head is measured before the output is
// cut, so the two together fit one message (cross-review 06.12.2026).
func detailsHead(d toolDetail) string {
	title := detailTitle(d)
	var sb strings.Builder
	sb.WriteString(icon(d) + " " + title + "\n\n")
	if fold := strings.TrimSpace(d.Fold); fold != "" {
		sb.WriteString("🔁 " + fold + "\n\n")
	}
	// The command in full, when the one-line title had to shorten it: this is
	// the half of a call the web shows above the output, and a chat would
	// otherwise lose what was run.
	if cmd := strings.TrimSpace(d.Command); cmd != "" && oneLine(cmd) != title {
		sb.WriteString("Команда:\n" + truncateRunes(cmd, detailCommandRunes) + "\n\n")
	}

	return sb.String()
}

func detailPages(d toolDetail) []string {
	body := strings.TrimRight(d.Body, "\n")
	if strings.TrimSpace(body) == "" {
		return []string{""}
	}
	// A page holds what the head above it and the page line below it leave of the
	// message budget, counted in the units the platform counts. splitText is the
	// same cutting an answer takes, so a page can never be longer than a message
	// may be (cross-review 06.12.2026).
	limit := detailPageRunes
	if room := maxTextRunes - sentUnits(detailsHead(d)) - detailPageLineRunes; room < limit {
		limit = room
	}
	if limit < detailPageMin {
		limit = detailPageMin
	}
	// The pages hold the output between them, character for character: a page cut
	// that trims what stands between two pages loses lines of the output, which is
	// the one thing a details view exists to show (the answer's own splitText
	// trims, and trimming is right for prose and wrong here).
	runes := []rune(body)
	pages := make([]string, 0, len(runes)/limit+1)
	for len(runes) > 0 {
		cut := sentCut(runes, limit)
		if cut <= 0 {
			cut = 1
		}
		pages = append(pages, string(runes[:cut]))
		runes = runes[cut:]
	}

	return pages
}

// sentCut is how many runes of r fit in limit units of the form that is sent,
// preferring to stop after a line break in the second half so a page reads as
// whole lines. It cuts, it does not trim.
func sentCut(r []rune, limit int) int {
	cut := unitsFitForSend(r, limit)
	if cut >= len(r) {
		return len(r)
	}
	for i := cut - 1; i > cut/2; i-- {
		if r[i] == '\n' {
			return i + 1
		}
	}

	return cut
}

// detailsCallback builds the payload of one details button: page 0 opens the
// call, a positive page turns to that page, pageCollapsed folds it again.
func detailsCallback(token string, page int) string {
	if page == 0 {
		return callbackActionDetails + ":" + token
	}

	return callbackActionDetails + ":" + token + ":" + strconv.Itoa(page)
}

// detailsView renders what a details press shows: the command, one page of its
// output, where in the output the page is, and the buttons that turn the pages.
// The collapsed form is the one-line message the call started as.
// icon is what leads an entry's view: the gear of a tool call unless the entry
// named its own.
func icon(d toolDetail) string {
	if d.Icon != "" {
		return d.Icon
	}

	return "⚙️"
}

// buttonText is what a folded entry offers: the details button unless the entry
// named its own.
func buttonText(d toolDetail) string {
	if d.ButtonText != "" {
		return d.ButtonText
	}

	return detailsButtonText
}

func detailsView(token string, d toolDetail, page int) (string, [][]Button) {
	title := detailTitle(d)
	if page == pageCollapsed {
		text := d.Collapsed
		if text == "" {
			text = icon(d) + " " + title
		}
		if fold := strings.TrimSpace(d.Fold); fold != "" {
			text = clipRunes(text+" · "+fold, maxTextRunes)
		}
		return text, [][]Button{{{Text: buttonText(d), Payload: detailsCallback(token, 0)}}}
	}
	pages := detailPages(d)
	if page < 0 || page >= len(pages) {
		page = 0
	}
	head := detailsHead(d)
	pageLine := ""
	if len(pages) > 1 {
		pageLine = "\n\nСтраница " + strconv.Itoa(page+1) + " из " + strconv.Itoa(len(pages))
	}
	body := strings.TrimSpace(pages[page])
	if body == "" {
		body = "(вывода нет)"
	}
	// The head and the page line are paid for first; what is left is the room the
	// output has. The three together never pass the message budget, counted in
	// the units the platform counts (cross-review 06.12.2026): a rune count let
	// 1200 of command plus 3500 of output leave as one message the API refuses,
	// and the person who pressed the button got nothing at all.
	if room := maxTextRunes - sentUnits(head) - sentUnits(pageLine); sentUnits(body) > room {
		body = clipSent(body, room)
	}
	var sb strings.Builder
	sb.WriteString(head)
	sb.WriteString(body)
	sb.WriteString(pageLine)
	row := make([]Button, 0, 3)
	if page > 0 {
		row = append(row, Button{Text: "◀", Payload: detailsCallback(token, page-1)})
	}
	if page < len(pages)-1 {
		row = append(row, Button{Text: "▶", Payload: detailsCallback(token, page+1)})
	}
	row = append(row, Button{Text: detailsCollapseText, Payload: detailsCallback(token, pageCollapsed)})

	return sb.String(), [][]Button{row}
}

// detailTitle is the one line a call is called by: what it ran once the
// arguments are known, the tool's name until then.
func detailTitle(d toolDetail) string {
	if cmd := strings.TrimSpace(d.Command); cmd != "" {
		return truncateRunes(oneLine(cmd), detailTitleRunes)
	}
	if title := truncateRunes(strings.TrimSpace(d.Title), detailTitleRunes); title != "" {
		return title
	}

	return "вызов инструмента"
}

// oneLine folds a command into one line, so the collapsed message stays a
// single line however the command was written.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// callArguments reads what a call was made with out of the update the agent
// sends when the call starts: the arguments travel as that update's text, so
// the chat can name a call the way the web does. It reports false for output
// that happens to be JSON but names none of the arguments.
func callArguments(items []acp.ToolCallResultItem) (string, bool) {
	raw := strings.TrimSpace(toolCallBody(items))
	if raw == "" || raw[0] != '{' {
		return "", false
	}
	var args map[string]any
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		return "", false
	}
	for _, key := range []string{"command", "cmd", "path", "file_path", "file", "query"} {
		if v, ok := args[key].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v), true
		}
	}

	return "", false
}

// postDetails puts one call into the chat with the button that opens it.
func (s *Sender) postDetails(callID, token, title string) string {
	text, buttons := detailsView(token, toolDetail{Title: title}, pageCollapsed)
	if s.b.sent.repeatCall(s.target, callID) {
		// The call already reached the chat by the other road of this turn; a
		// second card with the same button is noise, and the model did not run
		// the call twice.
		s.b.log.Debug("max: duplicate tool call dropped", "target", s.target, "call", callID)

		return ""
	}
	state, post := s.countCard(token, text, buttons)
	if !post {
		// The same call came again - a tool in a loop - or the turn has spent
		// its cards. Nothing goes out now: the card that already holds this call
		// carries the count when the turn ends, and the cards the cap swallowed
		// are named there in one line.
		if state != nil && state.count == 2 {
			s.b.log.Debug("max: a repeated tool card is folded", "target", s.target,
				"runes", len([]rune(text)))
		}

		return ""
	}
	mid, err := s.c.Send(s.ctx, Outgoing{Target: s.target, Text: text, Buttons: buttons})
	if err != nil {
		// The call happened and its details are lost with the message: at debug
		// nobody would ever notice the chat missing a step.
		s.b.log.Warn("max: tool call not posted", "err", err)

		return ""
	}
	s.mu.Lock()
	state.mid = mid
	s.mu.Unlock()
	// A card in the chat has to leave a line in the journal: a wall of cards
	// over an empty log is how this defect cost an hour on 02.12.2026.
	s.b.log.Debug("max: tool call posted", "target", s.target, "mid", mid,
		"runes", len([]rune(text)))

	return mid
}

// cardCap is how many cards one turn may put into a chat. A tool that gets
// stuck repeating itself used to fill the chat; the calls past this number are
// counted and named in a single line when the turn ends (02.12.2026).
const cardCap = 12

// cardState is one card of a turn: the message it became, the ways its button
// works, and how many times its call came.
type cardState struct {
	text    string
	buttons [][]Button
	mid     string
	count   int
	// token is the call the card was posted for, and tokens holds every call
	// that folded into it. The folded card is named by what its first call
	// really ran, and the count line lists the others, so a count never stands
	// in place of the commands themselves (02.12.2026).
	token  string
	tokens []string
}

// countCard decides whether the card of this call goes out. A text already seen
// in this turn folds into the card that holds it; past cardCap the rest are only
// counted, so one turn cannot fill a chat however hard the tool loops.
func (s *Sender) countCard(token, text string, buttons [][]Button) (*cardState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cards == nil {
		s.cards = make(map[string]*cardState)
	}
	if st, ok := s.cards[text]; ok {
		st.count++
		st.tokens = append(st.tokens, token)

		return st, false
	}
	st := &cardState{token: token, tokens: []string{token}, text: text, buttons: buttons, count: 1}
	s.cards[text] = st
	if s.cardsPosted >= cardCap {
		s.cardsHidden++

		return st, false
	}
	s.cardsPosted++

	return st, true
}

// cardNames lists up to three calls that folded into one card and are not the
// one the card is named by, so the count line says what actually ran.
func (s *Sender) cardNames(first string, tokens []string) []string {
	seen := map[string]bool{first: true}
	names := make([]string, 0, 3)
	for _, token := range tokens {
		d, ok := s.b.details.get(token)
		if !ok {
			continue
		}
		name := detailTitle(d)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
		if len(names) == 3 {
			break
		}
	}

	return names
}

// foldCards closes the cards of a finished turn: the card of a call that came
// more than once is edited to carry the count, and the calls the cap swallowed
// are named in one line. Neither adds a second card for the same call.
func (s *Sender) foldCards(ctx context.Context) {
	if s.isDetached() {
		return
	}
	s.mu.Lock()
	states := make([]cardState, 0, len(s.cards))
	for _, st := range s.cards {
		states = append(states, *st)
	}
	hidden := s.cardsHidden
	s.cards = nil
	s.cardsPosted = 0
	s.cardsHidden = 0
	s.mu.Unlock()

	for _, st := range states {
		if st.mid == "" || st.count < 2 {
			continue
		}
		first := ""
		if d, ok := s.b.details.get(st.token); ok {
			first = detailTitle(d)
		}
		note := repeatedTimes(st.count - 1)
		if names := s.cardNames(first, st.tokens); len(names) > 0 {
			note += ": " + strings.Join(names, "; ")
		}
		note = clipRunes(note, maxTextRunes)
		text, buttons := "", st.buttons
		if d, ok := s.b.details.setFold(st.token, note); ok {
			// The card is named by what its call runs now, not by the tool name
			// it carried when it was posted: the command arrives after the card,
			// and writing the old text over it dropped the command from the chat
			// (02.12.2026, «run_command · ещё 2 раза» instead of the command).
			// The count goes into the entry first, so opening the card and
			// folding it back keeps it.
			text, buttons = detailsView(st.token, d, pageCollapsed)
		} else {
			text = clipRunes(st.text+" · "+note, maxTextRunes)
		}
		if err := s.c.EditMessage(ctx, st.mid, text, buttons); err != nil {
			s.b.log.Debug("max: card not marked with its count", "err", err)
		}
	}
	if hidden > 0 {
		line := "⚙️ Ещё " + strconv.Itoa(hidden) + " " + stepsWord(hidden) +
			" не показываю: за один ход их было слишком много."
		if _, err := s.c.Send(ctx, Outgoing{Target: s.target, Text: line}); err != nil {
			s.b.log.Debug("max: the line about the hidden cards was not posted", "err", err)
		}
	}
}

// repeatedTimes names how often a call came after the first time, in the words
// a reader expects: «ещё 1 раз», «ещё 3 раза», «ещё 7 раз».
func repeatedTimes(n int) string {
	return "ещё " + strconv.Itoa(n) + " " + timesWord(n)
}

// timesWord is the Russian plural of «раз» for a count.
func timesWord(n int) string {
	if n%100 >= 11 && n%100 <= 14 {
		return "раз"
	}
	switch n % 10 {
	case 1:
		return "раз"
	case 2, 3, 4:
		return "раза"
	}

	return "раз"
}

// stepsWord is the Russian plural of «шаг» for a count.
func stepsWord(n int) string {
	if n%100 >= 11 && n%100 <= 14 {
		return "шагов"
	}
	switch n % 10 {
	case 1:
		return "шаг"
	case 2, 3, 4:
		return "шага"
	}

	return "шагов"
}

// renameDetails puts the command into the message the call already has, so the
// chat names a call by what it ran rather than by the tool that ran it, and
// gains no extra message for it.
func (s *Sender) renameDetails(token, mid string) {
	if token == "" || mid == "" {
		return
	}
	d, ok := s.b.details.get(token)
	if !ok {
		return
	}
	text, buttons := detailsView(token, d, pageCollapsed)
	if err := s.c.EditMessage(s.ctx, mid, text, buttons); err != nil {
		s.b.log.Debug("max: tool call not renamed", "err", err)
	}
}

// toolCallBody is what a tool call returned, as the ACP update carries it.
func toolCallBody(items []acp.ToolCallResultItem) string {
	var sb strings.Builder
	for _, item := range items {
		text := strings.TrimSpace(item.Content.Text)
		if text == "" {
			continue
		}
		if sb.Len() > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(text)
	}

	return sb.String()
}
