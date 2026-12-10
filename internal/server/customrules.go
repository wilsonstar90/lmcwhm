package server

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/wilsonstar90/lmcwhm/internal/customrules"
	"github.com/wilsonstar90/lmcwhm/internal/webenv"
)

func (s *Server) customRuleRoutes(r chi.Router) {
	if s.CustomRules == nil {
		return
	}
	r.Get("/customrules", s.handleCustomRules)
	r.Post("/customrules/preview", s.handlePreviewCustomRules)
	r.Put("/customrules", s.handleSaveCustomRules)
	r.Get("/customrules/history", s.handleCustomRulesHistory)
}
func customRulesErr(w http.ResponseWriter, err error) {
	status := 400
	if errors.Is(err, customrules.ErrChanged) {
		status = 409
	}
	if errors.Is(err, customrules.ErrVersion) {
		status = 428
	}
	writeErr(w, status, err)
}
func (s *Server) handleCustomRules(w http.ResponseWriter, r *http.Request) {
	set, err := s.CustomRules.Load(r.Context())
	if err != nil {
		customRulesErr(w, err)
		return
	}
	sources, _, err := s.CustomRules.Sources(r.Context(), set)
	if err != nil {
		customRulesErr(w, err)
		return
	}
	stats, err := s.CustomRules.Stats(r.Context())
	if err != nil {
		customRulesErr(w, err)
		return
	}
	sites := []map[string]any{}
	rows, err := s.Store.DB.QueryContext(r.Context(), "SELECT domain FROM sites WHERE passthrough=0 ORDER BY domain")
	if err != nil {
		customRulesErr(w, err)
		return
	}
	for rows.Next() {
		var domain string
		if err = rows.Scan(&domain); err != nil {
			rows.Close()
			customRulesErr(w, err)
			return
		}
		sites = append(sites, map[string]any{"domain": domain})
	}
	rows.Close()
	pages := []map[string]any{}
	if s.ErrPages != nil {
		ps, err := s.ErrPages.Pages(r.Context())
		if err != nil {
			customRulesErr(w, err)
			return
		}
		for _, p := range ps {
			pages = append(pages, map[string]any{"id": p.ID, "name": p.Name, "html": p.HTML})
		}
	}
	writeJSON(w, 200, map[string]any{"ruleset": set, "version": customrules.Version(set), "sources": sources, "sites": sites, "pages": pages, "stats": stats, "installed": s.Sites != nil && s.Sites.Env != nil && s.Sites.Env.Installed(r.Context())})
}

type customRuleInput struct {
	ReviewToken string             `json:"review_token"`
	Ruleset     webenv.HTTPRuleset `json:"ruleset"`
	Version     string             `json:"version"`
}

func (s *Server) handlePreviewCustomRules(w http.ResponseWriter, r *http.Request) {
	var in customRuleInput
	if err := decode(r, &in); err != nil {
		customRulesErr(w, err)
		return
	}
	if err := s.CustomRules.Validate(r.Context(), in.Ruleset); err != nil {
		customRulesErr(w, err)
		return
	}
	current, err := s.CustomRules.Load(r.Context())
	if err != nil {
		customRulesErr(w, err)
		return
	}
	if in.Version != "" && in.Version != customrules.Version(current) {
		customRulesErr(w, customrules.ErrChanged)
		return
	}
	writeJSON(w, 200, map[string]any{"version": customrules.Version(current), "before": current, "after": in.Ruleset, "applied": false, "review_token": s.customRuleReviewToken(customrules.Version(current), in.Ruleset)})
}
func (s *Server) handleSaveCustomRules(w http.ResponseWriter, r *http.Request) {
	var in customRuleInput
	if err := decode(r, &in); err != nil {
		customRulesErr(w, err)
		return
	}
	if in.Version == "" {
		customRulesErr(w, customrules.ErrVersion)
		return
	}
	if !hmac.Equal([]byte(in.ReviewToken), []byte(s.customRuleReviewToken(in.Version, in.Ruleset))) {
		customRulesErr(w, errors.New("customrules.preview_required"))
		return
	}
	before, err := s.CustomRules.Load(r.Context())
	if err != nil {
		customRulesErr(w, err)
		return
	}
	saved, err := s.CustomRules.Save(r.Context(), in.Ruleset, in.Version)
	if err != nil {
		customRulesErr(w, err)
		return
	}
	s.auditCat(r, "security", "customrules.save", customrules.Version(saved))
	applied := false
	id := ""
	if s.Sites != nil && s.Sites.Env != nil && s.Sites.Env.Installed(r.Context()) {
		id = s.Sites.ApplyAsync("customrules.apply")
		if err = s.Tasks.Wait(r.Context(), id); err != nil {
			// A disconnected client does not cancel the durable apply or undo its desired state.
			if r.Context().Err() != nil {
				return
			}
			// Only restore this draft if a concurrent writer has not replaced it.
			rollbackCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			restored := s.CustomRules.Restore(rollbackCtx, before, customrules.Version(saved)) == nil
			cancel()
			recoveryID := ""
			if restored {
				recoveryID = s.Sites.ApplyAsync("customrules.restore")
			}
			s.auditCat(r, "security", "customrules.apply_failed", id)
			writeJSON(w, 500, map[string]any{"code": "customrules.apply_failed", "configuration_restored": restored, "recovery_task_id": recoveryID, "task_id": id})
			return
		}
		applied = true
	}
	writeJSON(w, 200, map[string]any{"ruleset": saved, "version": customrules.Version(saved), "saved": true, "applied": applied, "task_id": id})
}
func (s *Server) handleCustomRulesHistory(w http.ResponseWriter, r *http.Request) {
	xs, err := s.CustomRules.History(r.Context())
	if err != nil {
		customRulesErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": xs})
}

func (s *Server) customRuleReviewToken(version string, set webenv.HTTPRuleset) string {
	b, _ := json.Marshal(set)
	mac := hmac.New(sha256.New, []byte(s.secret))
	mac.Write([]byte("customrules:" + version + ":"))
	mac.Write(b)
	return hex.EncodeToString(mac.Sum(nil))
}
