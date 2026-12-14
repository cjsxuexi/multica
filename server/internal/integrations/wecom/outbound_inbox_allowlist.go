package wecom

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// inboxIssueAllowlistMaxDepth bounds the walk up the parent chain. Issue trees
// are shallow in practice; the bound is what keeps a corrupt cycle from
// turning one notification into an unbounded loop of reads.
const inboxIssueAllowlistMaxDepth = 8

// issueParentLookup is the one read the allow-list needs: an issue's parent
// link. *db.Queries satisfies it.
type issueParentLookup interface {
	GetIssue(ctx context.Context, id pgtype.UUID) (db.Issue, error)
}

// inboxIssueAllowlist narrows which inbox notifications the smart bot pushes.
// A nil allow-list keeps the default: every inbox item for a bound member is
// pushed. A non-nil one pushes only items whose issue is a listed root or a
// descendant of one; items with no issue are not pushed. The in-app inbox is
// untouched either way — this decides only what is copied into WeCom.
type inboxIssueAllowlist struct {
	roots  map[string]struct{}
	issues issueParentLookup
}

// ParseInboxIssueAllowlist splits a comma- or whitespace-separated list of
// issue UUIDs, dropping blanks and anything that is not a UUID. It returns the
// accepted ids and the rejected tokens so the caller can log both.
func ParseInboxIssueAllowlist(raw string) (ids []string, rejected []string) {
	for _, tok := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == ';'
	}) {
		if u, err := util.ParseUUID(tok); err == nil && u.Valid {
			ids = append(ids, util.UUIDToString(u))
		} else {
			rejected = append(rejected, tok)
		}
	}
	return ids, rejected
}

// WithInboxIssueAllowlist limits inbox pushes to the given issue subtrees.
// rootIssueIDs are canonical UUID strings (see ParseInboxIssueAllowlist); an
// empty list leaves the default push-everything behaviour in place, so an
// unset variable can never silence the bot by accident.
func WithInboxIssueAllowlist(rootIssueIDs []string, issues issueParentLookup) OutboundOption {
	return func(o *Outbound) {
		if len(rootIssueIDs) == 0 || issues == nil {
			return
		}
		roots := make(map[string]struct{}, len(rootIssueIDs))
		for _, id := range rootIssueIDs {
			roots[strings.ToLower(id)] = struct{}{}
		}
		o.inboxAllow = &inboxIssueAllowlist{roots: roots, issues: issues}
	}
}

// allows reports whether the inbox item may be pushed. A lookup error stops
// the walk and refuses: with an allow-list configured, the safe failure is a
// card that stays in the in-app inbox, not one that leaks into WeCom.
func (a *inboxIssueAllowlist) allows(ctx context.Context, item map[string]any) bool {
	if a == nil {
		return true
	}
	id := strings.ToLower(inboxItemIssueID(item))
	for depth := 0; id != "" && depth <= inboxIssueAllowlistMaxDepth; depth++ {
		if _, ok := a.roots[id]; ok {
			return true
		}
		u, err := util.ParseUUID(id)
		if err != nil || !u.Valid {
			return false
		}
		issue, err := a.issues.GetIssue(ctx, u)
		if err != nil || !issue.ParentIssueID.Valid {
			return false
		}
		id = strings.ToLower(util.UUIDToString(issue.ParentIssueID))
	}
	return false
}
