package admin

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/TomasPetrik/vpn/backend/internal/maintenance"
	"github.com/TomasPetrik/vpn/backend/internal/retention"
)

type maintenanceView struct {
	Policy              retention.Policy
	HostApacheRotate    int
	HostNginxRotate     int
	Logs                []accessLogFile
	LogsTotal           string
	LogFiles            int
	Notice              string
	Error               string
	LastRetentionResult *maintenance.RetentionResult
}

func (h *Handler) loadMaintenanceView(r *http.Request) maintenanceView {
	v := maintenanceView{Notice: r.URL.Query().Get("notice")}
	ctx := r.Context()
	pol, err := h.retentionStore().Load(ctx)
	if err != nil {
		v.Error = "Could not load retention policy: " + err.Error()
		pol = retention.DefaultPolicy()
	}
	v.Policy = pol

	v.HostApacheRotate, _ = maintenance.ReadLogrotateDays("/etc/logrotate.d/apache2")
	v.HostNginxRotate, _ = maintenance.ReadLogrotateDays("/etc/logrotate.d/nginx")

	logs := listAccessLogFiles()
	v.Logs = logs
	v.LogFiles = len(logs)
	v.LogsTotal = humanBytes(accessLogTotalBytes(logs))
	return v
}

func (h *Handler) retentionStore() *retention.Store {
	return &retention.Store{DB: h.DB}
}

func (h *Handler) MaintenanceGet(w http.ResponseWriter, r *http.Request) {
	_ = h.Tmpl.ExecuteTemplate(w, "maintenance.html", map[string]any{
		"View": h.loadMaintenanceView(r),
		"CSRF": csrfFrom(r),
	})
}

func (h *Handler) MaintenancePost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if r.Form.Get("csrf") != csrfFrom(r) {
		http.Error(w, "csrf", 403)
		return
	}
	action := r.Form.Get("action")
	ctx := r.Context()
	log := slog.Default()

	switch action {
	case "save_policy":
		pol, err := parseRetentionForm(r)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if err := h.retentionStore().Save(ctx, pol); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		http.Redirect(w, r, "/admin/maintenance?notice="+url.QueryEscape("Retention policy saved."), http.StatusSeeOther)
		return

	case "sync_logrotate":
		pol, _ := h.retentionStore().Load(ctx)
		paths, err := maintenance.SyncAccessLogRotation(pol.AccessLogRotateDays)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		msg := "Updated logrotate on host: " + strings.Join(paths, ", ")
		http.Redirect(w, r, "/admin/maintenance?notice="+url.QueryEscape(msg), http.StatusSeeOther)
		return

	case "purge_dry", "purge_apply", "merge_dry", "merge_apply", "prune_peer_stats":
		h.runMaintenanceAction(w, r, action, log)
		return

	default:
		http.Error(w, "unknown action", 400)
	}
}

func parseRetentionForm(r *http.Request) (retention.Policy, error) {
	parse := func(name string) (int, error) {
		s := strings.TrimSpace(r.Form.Get(name))
		if s == "" {
			return 0, fmt.Errorf("missing %s", name)
		}
		return strconv.Atoi(s)
	}
	var pol retention.Policy
	var err error
	if pol.ClientIPDays, err = parse("client_ip_days"); err != nil {
		return pol, err
	}
	if pol.DiagnosticsDays, err = parse("diagnostics_days"); err != nil {
		return pol, err
	}
	if pol.InactiveDeviceMonths, err = parse("inactive_device_months"); err != nil {
		return pol, err
	}
	if pol.PeerStatsDays, err = parse("peer_stats_days"); err != nil {
		return pol, err
	}
	if pol.AccessLogRotateDays, err = parse("access_log_rotate_days"); err != nil {
		return pol, err
	}
	return pol, pol.Validate()
}

func (h *Handler) runMaintenanceAction(w http.ResponseWriter, r *http.Request, action string, log *slog.Logger) {
	ctx := r.Context()
	view := h.loadMaintenanceView(r)
	apply := strings.HasSuffix(action, "_apply")

	switch action {
	case "purge_dry", "purge_apply":
		pol, err := h.retentionStore().Load(ctx)
		if err != nil {
			pol = retention.DefaultPolicy()
		}
		res, err := maintenance.PurgeRetention(ctx, h.DB, h.WG, log, apply, pol)
		if err != nil {
			view.Error = err.Error()
		} else {
			view.LastRetentionResult = &res
			if apply {
				view.Notice = fmt.Sprintf(
					"Retention purge applied — diagnostics %d, inactive devices %d, stale IPs cleared %d, WG peers removed %d.",
					res.DiagnosticsDeleted, res.InactiveDevices, res.StaleIPDevices, res.WGPeersRemoved,
				)
			} else {
				view.Notice = fmt.Sprintf(
					"Dry run — would clear %d stale IPs, delete %d diagnostics, %d inactive devices.",
					res.StaleIPDevices, res.DiagnosticsDeleted, res.InactiveDevices,
				)
			}
		}

	case "merge_dry", "merge_apply":
		if err := maintenance.MergeDuplicateModels(ctx, h.DB, h.WG, log, apply); err != nil {
			view.Error = err.Error()
		} else if apply {
			view.Notice = "Merge duplicate device models finished. Check server logs for details."
		} else {
			view.Notice = "Dry run for merge duplicate models finished. Check server logs for counts."
		}

	case "prune_peer_stats":
		if h.Peers == nil {
			view.Error = "peer service not configured"
		} else if err := h.Peers.PruneStatsNow(ctx); err != nil {
			view.Error = err.Error()
		} else {
			view.Notice = "Peer stats prune ran using the current peer stats retention setting."
		}
	}

	_ = h.Tmpl.ExecuteTemplate(w, "maintenance.html", map[string]any{
		"View": view, "CSRF": csrfFrom(r),
	})
}

func (h *Handler) MaintenanceLogDownload(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("file")
	path, err := resolveAccessLogDownload(name)
	if err != nil {
		http.Error(w, "not found", 404)
		return
	}
	safe := strings.ReplaceAll(filepath.Base(name), `"`, "")
	w.Header().Set("Content-Disposition", `attachment; filename="`+safe+`"`)
	http.ServeFile(w, r, path)
}