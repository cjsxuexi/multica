package wecom

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

const (
	allowRoot   = "01a19f8f-0650-7121-be08-151fbf299aca"
	allowChild  = "01a19f90-0000-7000-8000-000000000001"
	allowGrand  = "01a19f90-0000-7000-8000-000000000002"
	allowOther  = "01a19f4b-ddf0-77f8-bcb0-08ee1b8a5388"
	allowBroken = "01a19f90-0000-7000-8000-0000000000ff"
)

// fakeIssueParents maps issue id -> parent id ("" = no parent). A missing key
// answers an error, the way a deleted issue would.
type fakeIssueParents map[string]string

func (f fakeIssueParents) GetIssue(_ context.Context, id pgtype.UUID) (db.Issue, error) {
	parent, ok := f[util.UUIDToString(id)]
	if !ok {
		return db.Issue{}, errors.New("not found")
	}
	var issue db.Issue
	issue.ID = id
	if parent != "" {
		issue.ParentIssueID, _ = util.ParseUUID(parent)
	}
	return issue, nil
}

func allowlistFor(t *testing.T, roots []string, parents fakeIssueParents) *inboxIssueAllowlist {
	t.Helper()
	o := &Outbound{}
	WithInboxIssueAllowlist(roots, parents)(o)
	return o.inboxAllow
}

func TestInboxIssueAllowlist_RootAndDescendantsOnly(t *testing.T) {
	parents := fakeIssueParents{
		allowRoot:  "",
		allowChild: allowRoot,
		allowGrand: allowChild,
		allowOther: "",
	}
	a := allowlistFor(t, []string{allowRoot}, parents)
	ctx := context.Background()
	cases := []struct {
		name string
		item map[string]any
		want bool
	}{
		{"root itself", map[string]any{"issue_id": allowRoot}, true},
		{"child", map[string]any{"issue_id": allowChild}, true},
		{"grandchild", map[string]any{"issue_id": allowGrand}, true},
		{"pointer issue id", map[string]any{"issue_id": ptr(allowChild)}, true},
		{"unrelated issue", map[string]any{"issue_id": allowOther}, false},
		{"no issue", map[string]any{"type": "invitation"}, false},
		{"lookup error", map[string]any{"issue_id": allowBroken}, false},
	}
	for _, tc := range cases {
		if got := a.allows(ctx, tc.item); got != tc.want {
			t.Errorf("%s: allows = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestInboxIssueAllowlist_UnsetAllowsEverything(t *testing.T) {
	if a := allowlistFor(t, nil, fakeIssueParents{}); a != nil {
		t.Fatalf("empty roots must leave the allow-list off, got %+v", a)
	}
	var a *inboxIssueAllowlist
	if !a.allows(context.Background(), map[string]any{"type": "anything"}) {
		t.Fatal("nil allow-list must allow every item")
	}
}

func TestInboxIssueAllowlist_CycleTerminates(t *testing.T) {
	parents := fakeIssueParents{allowChild: allowGrand, allowGrand: allowChild}
	a := allowlistFor(t, []string{allowRoot}, parents)
	if a.allows(context.Background(), map[string]any{"issue_id": allowChild}) {
		t.Fatal("a parent cycle outside the allow-list must not be allowed")
	}
}

func TestParseInboxIssueAllowlist(t *testing.T) {
	ids, rejected := ParseInboxIssueAllowlist(" 01A19F8F-0650-7121-BE08-151FBF299ACA , COM-395;;" + allowOther + "\n")
	if len(ids) != 2 || ids[0] != allowRoot || ids[1] != allowOther {
		t.Fatalf("ids = %v", ids)
	}
	if len(rejected) != 1 || rejected[0] != "COM-395" {
		t.Fatalf("rejected = %v", rejected)
	}
}

func ptr(s string) *string { return &s }
