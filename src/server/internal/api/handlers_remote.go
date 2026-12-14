package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/ar-net/ar-net-panel/server/internal/audit"
	"github.com/ar-net/ar-net-panel/server/internal/remotedesk"
	"github.com/ar-net/ar-net-panel/server/internal/store"
)

// RemoteStartRequest represents the request to start a remote desktop session.
type RemoteStartRequest struct {
	TOTPCode       string `json:"totp_code" example:"123456"`
	ViewOnly       bool   `json:"view_only" example:"false"`
	RequireConsent bool   `json:"require_consent" example:"true"`
	BlockInput     bool   `json:"block_input" example:"false"`
	MonitorIndex   int    `json:"monitor_index" example:"0"`
	MultiAdmin     bool   `json:"multi_admin" example:"false"`
}

// RemoteStartResponse represents the response after starting a remote session.
type RemoteStartResponse struct {
	OK           bool   `json:"ok" example:"true"`
	SessionID    string `json:"session_id" example:"550e8400-e29b-41d4-a716-446655440000"`
	Hostname     string `json:"hostname" example:"DESKTOP-ABC123"`
	ViewOnly     bool   `json:"view_only" example:"false"`
	BlockInput   bool   `json:"block_input" example:"false"`
	MonitorIndex int    `json:"monitor_index" example:"0"`
	MultiAdmin   bool   `json:"multi_admin" example:"false"`
	ExpiresAt    string `json:"expires_at" example:"2024-01-15T11:00:00Z"`
	CommandID    string `json:"command_id" example:"550e8400-e29b-41d4-a716-446655440001"`
	WSPath       string `json:"ws_path" example:"/api/v1/remote/550e8400-e29b-41d4-a716-446655440000/ws"`
	UseRelay     bool   `json:"use_relay" example:"false"`
	ViaRelay     bool   `json:"via_relay" example:"false"`
	RelayReason  string `json:"relay_reason,omitempty" example:"agent_behind_nat"`
	Note         string `json:"note" example:"Agent połączy się w następnym cyklu (~5 s jeśli online). Podgląd w oknie pulpitu."`
}

// RemoteStopResponse represents the response after stopping a remote session.
type RemoteStopResponse struct {
	OK bool `json:"ok" example:"true"`
}

// RemoteStatusResponse represents the status of a remote session.
type RemoteStatusResponse struct {
	SessionID       string `json:"session_id" example:"550e8400-e29b-41d4-a716-446655440000"`
	AgentID         string `json:"agent_id" example:"550e8400-e29b-41d4-a716-446655440001"`
	Status          string `json:"status" example:"active"`
	ViewOnly        bool   `json:"view_only" example:"false"`
	BlockInput      bool   `json:"block_input" example:"false"`
	Width           int    `json:"width" example:"1920"`
	Height          int    `json:"height" example:"1080"`
	Error           string `json:"error,omitempty" example:""`
	CreatedAt       string `json:"created_at" example:"2024-01-15T10:30:00Z"`
	ExpiresAt       string `json:"expires_at" example:"2024-01-15T11:00:00Z"`
	LastFrameAt     *string `json:"last_frame_at,omitempty" example:"2024-01-15T10:35:00Z"`
	FrameSeq        int64  `json:"frame_seq" example:"150"`
	AgentConnected  bool   `json:"agent_connected" example:"true"`
	StreamPhase     string `json:"stream_phase" example:"streaming"`
	HelperState     string `json:"helper_state" example:"ready"`
	Desktop         string `json:"desktop" example:"default"`
	SecureDesktop   bool   `json:"secure_desktop" example:"false"`
	LastFrameAgeMs  int64  `json:"last_frame_age_ms" example:"500"`
	BytesUploaded   int64  `json:"bytes_uploaded" example:"1024000"`
	StallCount      int    `json:"stall_count" example:"0"`
	WSPath          string `json:"ws_path" example:"/api/v1/remote/550e8400-e29b-41d4-a716-446655440000/ws"`
	ViaRelay        bool   `json:"via_relay" example:"false"`
	UseRelay        bool   `json:"use_relay" example:"false"`
}

// RemoteInputRequest represents input events for a remote session.
type RemoteInputRequest struct {
	Events []remotedesk.InputEvent `json:"events"`
}

// RemoteInputResponse represents the response after sending input.
type RemoteInputResponse struct {
	OK     bool `json:"ok" example:"true"`
	Queued int  `json:"queued" example:"5"`
}

// handleRemoteStart godoc
// @Summary Start remote desktop session
// @Description Start a new remote desktop session for an agent.
// @Tags Remote Desktop
// @Security CookieAuth
// @Accept json
// @Produce json
// @Param id path string true "Agent ID (UUID)" format(uuid)
// @Param request body RemoteStartRequest true "Remote session parameters"
// @Success 200 {object} RemoteStartResponse
// @Failure 400 {object} map[string]string "Bad request"
// @Failure 401 {object} map[string]string "Unauthorized"
// @Failure 404 {object} map[string]string "Agent not found"
// @Failure 409 {object} map[string]string "Agent revoked"
// @Failure 503 {object} map[string]string "Remote desktop unavailable"
// @Router /remote/{id}/start [post]
func (s *Server) handleRemoteStart(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")
	var req struct {
		TOTPCode       string `json:"totp_code"`
		ViewOnly       bool   `json:"view_only"`
		RequireConsent bool   `json:"require_consent"`
		BlockInput     bool   `json:"block_input"`
		MonitorIndex   int    `json:"monitor_index"`
		MultiAdmin     bool   `json:"multi_admin"`
	}
	if !s.decode(w, r, &req) {
		return
	}
	if !reUUID.MatchString(agentID) {
		writeErr(w, 404, "not_found", "Nie znaleziono agenta.")
		return
	}
	if !s.reauth(w, r, req.TOTPCode) {
		return
	}
	if ok, err := s.agentVisible(r, agentID); err != nil {
		s.internalErr(w, r, err)
		return
	} else if !ok {
		writeErr(w, 404, "not_found", "Nie znaleziono agenta.")
		return
	}
	if s.Remote == nil {
		writeErr(w, 503, "unavailable", "Moduł pulpitu zdalnego niedostępny.")
		return
	}
	var host, status string
	err := s.Store.DB.QueryRow(r.Context(), `SELECT hostname, status::text FROM agents WHERE id=$1::uuid`, agentID).Scan(&host, &status)
	if err == pgx.ErrNoRows {
		writeErr(w, 404, "not_found", "Nie znaleziono agenta.")
		return
	}
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	if status == "revoked" {
		writeErr(w, 409, "revoked", "Agent jest odwołany.")
		return
	}
	useRelay, relayReason := s.agentPreferRelay(r.Context(), agentID)
	plain, hash, err := remotedesk.NewToken()
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	expires := time.Now().Add(30 * time.Minute)
	uid := current(r).User.ID
	var sessionID, cmdID string
	monitorIdx := req.MonitorIndex
	if monitorIdx < 0 {
		monitorIdx = 0
	}
	if monitorIdx > 15 {
		monitorIdx = 15
	}
	err = s.txAudit(r, func(tx pgx.Tx) (audit.Entry, error) {
		// End previous active sessions unless multi-admin join (second viewer keeps stream).
		if !req.MultiAdmin {
			_, _ = tx.Exec(r.Context(), `UPDATE remote_sessions SET status='ended', ended_at=now()
				WHERE agent_id=$1::uuid AND status IN ('pending','active')`, agentID)
		}
		blockInput := req.BlockInput && !req.ViewOnly
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO remote_sessions (agent_id, started_by, view_only, block_input, monitor_index, multi_admin, status, token_hash, expires_at)
			VALUES ($1::uuid,$2::uuid,$3,$4,$5,$6,'pending',$7,$8) RETURNING id::text`,
			agentID, uid, req.ViewOnly, blockInput, monitorIdx, req.MultiAdmin, hash, expires).Scan(&sessionID); err != nil {
			return audit.Entry{}, err
		}
		payload := map[string]any{
			"session_id":      sessionID,
			"token":           plain,
			"view_only":       req.ViewOnly,
			"block_input":     blockInput,
			"monitor_index":   monitorIdx,
			"require_consent": req.RequireConsent, // agent ≥ 0.10.16: show consent dialog to logged-on user
			"fps":             12,
			"quality":         72,
			"max_width":       1920,
		}
		if useRelay {
			payload["use_relay"] = true
			payload["relay_ws_path"] = "agent/v1/relay/session/" + sessionID
		}
		var err error
		cmdID, err = store.EnqueueCommand(r.Context(), tx, s.CmdSigner, agentID, "remote_desktop", payload, 35*time.Minute, &uid, &uid)
		if err != nil {
			return audit.Entry{}, err
		}
		_, _ = tx.Exec(r.Context(), `UPDATE remote_sessions SET command_id=$2::uuid WHERE id=$1::uuid`, sessionID, cmdID)
		return audit.Entry{Action: "remote.start", ObjectType: "remote_session", ObjectID: sessionID,
			Details: map[string]any{"agent_id": agentID, "hostname": host, "view_only": req.ViewOnly,
				"block_input": blockInput, "command_id": cmdID}}, nil
	})
	if err != nil {
		s.txErr(w, r, err)
		return
	}
	blockInput := req.BlockInput && !req.ViewOnly
	live := &remotedesk.Live{
		SessionID: sessionID, AgentID: agentID, ViewOnly: req.ViewOnly, BlockInput: blockInput,
		MonitorIndex: monitorIdx, TokenHash: hash,
		StreamPhase: remotedesk.PhaseConnecting, ViaRelay: useRelay,
	}
	s.Remote.Put(live)
	if useRelay && s.Agents != nil && s.Agents.Relay != nil {
		s.Agents.Relay.PushAttach(agentID, sessionID, plain)
	}
	writeJSON(w, 200, map[string]any{
		"ok": true, "session_id": sessionID, "hostname": host, "view_only": req.ViewOnly,
		"block_input": blockInput, "monitor_index": monitorIdx, "multi_admin": req.MultiAdmin,
		"expires_at": expires, "command_id": cmdID,
		"ws_path":    "/api/v1/remote/" + sessionID + "/ws",
		"use_relay":  useRelay,
		"via_relay":  useRelay,
		"relay_reason": relayReason,
		"note":       "Agent połączy się w następnym cyklu (~5 s jeśli online). Podgląd w oknie pulpitu.",
	})
}

// handleRemoteStop godoc
// @Summary Stop remote desktop session
// @Description Stop an active remote desktop session.
// @Tags Remote Desktop
// @Security CookieAuth
// @Produce json
// @Param id path string true "Session ID (UUID)" format(uuid)
// @Success 200 {object} RemoteStopResponse
// @Failure 401 {object} map[string]string "Unauthorized"
// @Failure 404 {object} map[string]string "Session not found"
// @Failure 409 {object} map[string]string "Session not active"
// @Router /remote/{id}/stop [post]
func (s *Server) handleRemoteStop(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !reUUID.MatchString(id) {
		writeErr(w, 404, "not_found", "Nie znaleziono sesji.")
		return
	}
	if !s.remoteSessionVisible(w, r, id) {
		return
	}
	// Ending a live session only needs an authenticated panel session (no TOTP step).
	if current(r) == nil {
		writeErr(w, 401, "unauthorized", "Wymagane zalogowanie.")
		return
	}
	err := s.txAudit(r, func(tx pgx.Tx) (audit.Entry, error) {
		tag, err := tx.Exec(r.Context(), `UPDATE remote_sessions SET status='ended', ended_at=now()
			WHERE id=$1::uuid AND status IN ('pending','active')`, id)
		if err != nil {
			return audit.Entry{}, err
		}
		if tag.RowsAffected() == 0 {
			return audit.Entry{}, userErr{409, "bad_state", "Sesja nie jest aktywna."}
		}
		// Avoid agent hello→404 after the operator cancels while still waiting.
		_, _ = tx.Exec(r.Context(), `UPDATE commands SET status='cancelled', finished_at=now()
			WHERE id = (SELECT command_id FROM remote_sessions WHERE id=$1::uuid)
			  AND type='remote_desktop' AND status IN ('queued','delivered')`, id)
		return audit.Entry{Action: "remote.stop", ObjectType: "remote_session", ObjectID: id}, nil
	})
	if err != nil {
		s.txErr(w, r, err)
		return
	}
	if s.Remote != nil {
		s.Remote.End(id)
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// handleRemoteStatus godoc
// @Summary Get remote desktop session status
// @Description Get the current status of a remote desktop session.
// @Tags Remote Desktop
// @Security CookieAuth
// @Produce json
// @Param id path string true "Session ID (UUID)" format(uuid)
// @Success 200 {object} RemoteStatusResponse
// @Failure 401 {object} map[string]string "Unauthorized"
// @Failure 404 {object} map[string]string "Session not found"
// @Router /remote/{id} [get]
func (s *Server) handleRemoteStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !reUUID.MatchString(id) {
		writeErr(w, 404, "not_found", "Nie znaleziono sesji.")
		return
	}
	if !s.remoteSessionVisible(w, r, id) {
		return
	}
	var agentID, status, errMsg string
	var viewOnly, blockInput bool
	var w0, h0 int
	var expires, created time.Time
	var lastFrame *time.Time
	err := s.Store.DB.QueryRow(r.Context(), `
		SELECT agent_id::text, view_only, COALESCE(block_input,false), status, width, height, error, created_at, expires_at, last_frame_at
		FROM remote_sessions WHERE id=$1::uuid`, id).
		Scan(&agentID, &viewOnly, &blockInput, &status, &w0, &h0, &errMsg, &created, &expires, &lastFrame)
	if err == pgx.ErrNoRows {
		writeErr(w, 404, "not_found", "Nie znaleziono sesji.")
		return
	}
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	out := map[string]any{
		"session_id": id, "agent_id": agentID, "status": status, "view_only": viewOnly,
		"block_input": blockInput,
		"width": w0, "height": h0, "error": errMsg, "created_at": created, "expires_at": expires,
		"last_frame_at": lastFrame, "frame_seq": int64(0), "agent_connected": false,
		"stream_phase": remotedesk.PhaseConnecting, "helper_state": "", "desktop": "",
		"secure_desktop": false, "last_frame_age_ms": int64(-1), "bytes_uploaded": int64(0),
		"stall_count": 0, "ws_path": "/api/v1/remote/" + id + "/ws",
		"via_relay": false, "use_relay": false,
	}
	if s.Remote != nil {
		if live := s.Remote.Get(id); live != nil {
			snap := live.StatusSnapshot()
			for k, v := range snap {
				out[k] = v
			}
			if w1, ok := snap["width"].(int); ok && w1 > 0 {
				out["width"] = w1
			}
			if h1, ok := snap["height"].(int); ok && h1 > 0 {
				out["height"] = h1
			}
		}
	}
	writeJSON(w, 200, out)
}

// handleRemoteFrame godoc
// @Summary Get remote desktop frame
// @Description Get the latest frame (JPEG) from a remote desktop session via long-polling.
// @Tags Remote Desktop
// @Security CookieAuth
// @Produce image/jpeg
// @Param id path string true "Session ID (UUID)" format(uuid)
// @Param wait_ms query integer false "Max wait time in milliseconds" default(0) maximum(5000)
// @Param since query integer false "Frame sequence number to wait for"
// @Success 200 {file} binary "JPEG frame"
// @Success 204 "No new frame"
// @Failure 401 {object} map[string]string "Unauthorized"
// @Failure 404 {object} map[string]string "Session not found"
// @Failure 410 {object} map[string]string "Session ended"
// @Header 200 {string} X-Frame-Seq "Frame sequence number"
// @Header 200 {string} X-Frame-Width "Frame width"
// @Header 200 {string} X-Frame-Height "Frame height"
// @Router /remote/{id}/frame [get]
func (s *Server) handleRemoteFrame(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !reUUID.MatchString(id) || s.Remote == nil {
		writeErr(w, 404, "not_found", "Nie znaleziono sesji.")
		return
	}
	if !s.remoteSessionVisible(w, r, id) {
		return
	}
	live := s.Remote.Get(id)
	if live == nil {
		writeErr(w, 404, "not_found", "Sesja wygasła lub nieaktywna.")
		return
	}
	wait, _ := strconv.Atoi(r.URL.Query().Get("wait_ms"))
	if wait < 0 {
		wait = 0
	}
	if wait > 5000 {
		wait = 5000
	}
	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	jpeg, seq, width, height, ended := live.WaitFrame(since, time.Duration(wait)*time.Millisecond)
	if ended {
		writeErr(w, 410, "ended", "Sesja zakończona.")
		return
	}
	if len(jpeg) > 0 && seq > since {
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("X-Frame-Seq", strconv.FormatInt(seq, 10))
		w.Header().Set("X-Frame-Width", strconv.Itoa(width))
		w.Header().Set("X-Frame-Height", strconv.Itoa(height))
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(200)
		_, _ = w.Write(jpeg)
		return
	}
	w.Header().Set("X-Frame-Seq", strconv.FormatInt(seq, 10))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(204)
}

// handleRemoteInput godoc
// @Summary Send input to remote desktop session
// @Description Send keyboard/mouse input events to an active remote desktop session.
// @Tags Remote Desktop
// @Security CookieAuth
// @Accept json
// @Produce json
// @Param id path string true "Session ID (UUID)" format(uuid)
// @Param request body RemoteInputRequest true "Input events"
// @Success 200 {object} RemoteInputResponse
// @Failure 401 {object} map[string]string "Unauthorized"
// @Failure 403 {object} map[string]string "View only session"
// @Failure 404 {object} map[string]string "Session not found"
// @Router /remote/{id}/input [post]
func (s *Server) handleRemoteInput(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !reUUID.MatchString(id) || s.Remote == nil {
		writeErr(w, 404, "not_found", "Nie znaleziono sesji.")
		return
	}
	if !s.remoteSessionVisible(w, r, id) {
		return
	}
	live := s.Remote.Get(id)
	if live == nil {
		writeErr(w, 404, "not_found", "Sesja wygasła lub nieaktywna.")
		return
	}
	if live.ViewOnly {
		writeErr(w, 403, "view_only", "Sesja tylko do podglądu.")
		return
	}
	var req struct {
		Events []remotedesk.InputEvent `json:"events"`
	}
	if !s.decode(w, r, &req) {
		return
	}
	if len(req.Events) > 100 {
		req.Events = req.Events[:100]
	}
	live.PushInput(req.Events)
	writeJSON(w, 200, map[string]any{"ok": true, "queued": len(req.Events)})
}

// handleRemoteWS carries input + status only. Video stays on HTTP long-poll so
// layout toggles (fit/1:1) and proxy buffering cannot stall or kill the console.
func (s *Server) handleRemoteWS(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !reUUID.MatchString(id) || s.Remote == nil {
		writeErr(w, 404, "not_found", "Nie znaleziono sesji.")
		return
	}
	if !s.remoteSessionVisible(w, r, id) {
		return
	}
	if current(r) == nil {
		writeErr(w, 401, "unauthorized", "Wymagane zalogowanie.")
		return
	}
	live := s.Remote.Get(id)
	if live == nil {
		writeErr(w, 404, "not_found", "Sesja wygasła lub nieaktywna.")
		return
	}
	ws, err := remotedesk.UpgradeWebSocket(w, r)
	if err != nil {
		writeErr(w, 400, "bad_upgrade", err.Error())
		return
	}
	defer ws.Close()

	_ = ws.WriteText(mustJSON(map[string]any{"type": "hello", "session_id": id, "view_only": live.ViewOnly, "video": "http"}))

	errCh := make(chan error, 1)
	go func() {
		for {
			op, payload, err := ws.ReadMessage()
			if err != nil {
				errCh <- err
				return
			}
			switch op {
			case 0x8:
				errCh <- nil
				return
			case 0x9:
				_ = ws.WritePong(payload)
			case 0xA:
			case 0x1:
				var msg struct {
					Type   string                  `json:"type"`
					Events []remotedesk.InputEvent `json:"events"`
				}
				if json.Unmarshal(payload, &msg) != nil {
					continue
				}
				switch msg.Type {
				case "input":
					if !live.ViewOnly && len(msg.Events) > 0 {
						if len(msg.Events) > 100 {
							msg.Events = msg.Events[:100]
						}
						live.PushInput(msg.Events)
					}
				case "ping":
					_ = ws.WriteText([]byte(`{"type":"pong"}`))
				}
			}
		}
	}()

	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-errCh:
			return
		case <-ticker.C:
			if live.IsEnded() {
				_ = ws.WriteText([]byte(`{"type":"ended"}`))
				return
			}
			snap := live.StatusSnapshot()
			snap["type"] = "status"
			_ = ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := ws.WriteText(mustJSON(snap)); err != nil {
				return
			}
			if err := ws.WritePing([]byte("hb")); err != nil {
				return
			}
		}
	}
}

// remoteSessionVisible hides another client's desktop session when MSP context is set.
func (s *Server) remoteSessionVisible(w http.ResponseWriter, r *http.Request, sessionID string) bool {
	var agentID string
	err := s.Store.DB.QueryRow(r.Context(), `SELECT agent_id::text FROM remote_sessions WHERE id=$1::uuid`, sessionID).Scan(&agentID)
	if err == pgx.ErrNoRows {
		writeErr(w, 404, "not_found", "Nie znaleziono sesji.")
		return false
	}
	if err != nil {
		s.internalErr(w, r, err)
		return false
	}
	ok, err := s.agentVisible(r, agentID)
	if err != nil {
		s.internalErr(w, r, err)
		return false
	}
	if !ok {
		writeErr(w, 404, "not_found", "Nie znaleziono sesji.")
		return false
	}
	return true
}

// Recording request/response types

// RemoteRecordingStartRequest represents the request to start recording.
type RemoteRecordingStartRequest struct {
	TOTPCode string `json:"totp_code"`
}

// RemoteRecordingStartResponse represents the response after starting recording.
type RemoteRecordingStartResponse struct {
	OK          bool   `json:"ok" example:"true"`
	RecordingID string `json:"recording_id" example:"550e8400-e29b-41d4-a716-446655440000"`
	SessionID   string `json:"session_id" example:"550e8400-e29b-41d4-a716-446655440000"`
	Status      string `json:"status" example:"recording"`
	Message     string `json:"message" example:"Recording started"`
}

// RemoteRecordingStopResponse represents the response after stopping recording.
type RemoteRecordingStopResponse struct {
	OK          bool   `json:"ok" example:"true"`
	RecordingID string `json:"recording_id" example:"550e8400-e29b-41d4-a716-446655440000"`
	Status      string `json:"status" example:"completed"`
	Duration    int    `json:"duration_seconds" example:"120"`
	SizeBytes   int64  `json:"size_bytes" example:"10485760"`
	Message     string `json:"message" example:"Recording completed"`
}

// RemoteRecordingStatusResponse represents the status of a recording.
type RemoteRecordingStatusResponse struct {
	ID                  string  `json:"id" example:"550e8400-e29b-41d4-a716-446655440000"`
	SessionID           string  `json:"session_id" example:"550e8400-e29b-41d4-a716-446655440000"`
	AgentID             string  `json:"agent_id" example:"550e8400-e29b-41d4-a716-446655440001"`
	RecordedBy          string  `json:"recorded_by" example:"550e8400-e29b-41d4-a716-446655440002"`
	StartedAt           string  `json:"started_at" example:"2024-01-15T10:30:00Z"`
	EndedAt             *string `json:"ended_at,omitempty" example:"2024-01-15T10:32:00Z"`
	DurationSeconds     int     `json:"duration_seconds" example:"120"`
	StorageBackend      string  `json:"storage_backend" example:"s3"`
	StorageBucket       string  `json:"storage_bucket" example:"arnet-recordings"`
	StorageKeyPrefix    string  `json:"storage_key_prefix" example:"recordings/session-id/recording-id"`
	ChunkDurationSec    int     `json:"chunk_duration_sec" example:"30"`
	MimeType            string  `json:"mime_type" example:"video/webm"`
	VideoCodec          string  `json:"video_codec" example:"vp9"`
	AudioCodec          string  `json:"audio_codec" example:"opus"`
	TotalSizeBytes      int64   `json:"total_size_bytes" example:"10485760"`
	Status              string  `json:"status" example:"recording"`
	ErrorMessage        string  `json:"error_message,omitempty" example:""`
}

// RemoteRecordingListResponse represents a list of recordings.
type RemoteRecordingListResponse struct {
	Recordings []RemoteRecordingStatusResponse `json:"recordings"`
	Total      int                             `json:"total"`
}

// RemoteRecordingDownloadResponse represents a presigned download URL.
type RemoteRecordingDownloadResponse struct {
	URL    string `json:"url" example:"https://s3.example.com/bucket/key?signature=..."`
	Expiry int64  `json:"expiry_seconds" example:"3600"`
}

// RemoteRecordingPlaybackResponse represents a streaming playback URL.
type RemoteRecordingPlaybackResponse struct {
	URL    string `json:"url" example:"https://s3.example.com/bucket/playlist.m3u8?signature=..."`
	Expiry int64  `json:"expiry_seconds" example:"3600"`
}

// handleRemoteRecordingStart godoc
// @Summary Start recording a remote desktop session
// @Description Start recording video/audio of an active remote desktop session.
// @Tags Remote Desktop Recording
// @Security CookieAuth
// @Accept json
// @Produce json
// @Param id path string true "Session ID (UUID)" format(uuid)
// @Param request body RemoteRecordingStartRequest true "Recording start parameters"
// @Success 200 {object} RemoteRecordingStartResponse
// @Failure 400 {object} map[string]string "Bad request"
// @Failure 401 {object} map[string]string "Unauthorized"
// @Failure 404 {object} map[string]string "Session not found"
// @Failure 409 {object} map[string]string "Recording already in progress or not enabled"
// @Failure 503 {object} map[string]string "Recording unavailable"
// @Router /remote/{id}/recording/start [post]
func (s *Server) handleRemoteRecordingStart(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "id")
	if !reUUID.MatchString(sessionID) {
		writeErr(w, 404, "not_found", "Nie znaleziono sesji.")
		return
	}
	if !s.remoteSessionVisible(w, r, sessionID) {
		return
	}

	var req struct {
		TOTPCode string `json:"totp_code"`
	}
	if !s.decode(w, r, &req) {
		return
	}

	// Check if recording is enabled
	if s.RecordingManager == nil {
		writeErr(w, 503, "unavailable", "Moduł nagrywania niedostępny.")
		return
	}

	// Verify TOTP if required
	if !s.reauth(w, r, req.TOTPCode) {
		return
	}

	// Get session details
	var agentID string
	var status string
	err := s.Store.DB.QueryRow(r.Context(), `
		SELECT agent_id::text, status FROM remote_sessions WHERE id=$1::uuid`, sessionID).
		Scan(&agentID, &status)
	if err == pgx.ErrNoRows {
		writeErr(w, 404, "not_found", "Nie znaleziono sesji.")
		return
	}
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	if status != "active" {
		writeErr(w, 409, "bad_state", "Sesja nie jest aktywna.")
		return
	}

	uid := current(r).User.ID

	// Check for existing active recording
	if _, ok := s.RecordingManager.GetRecordingBySession(sessionID); ok {
		writeErr(w, 409, "already_recording", "Nagranie już trwa dla tej sesji.")
		return
	}

	// Start recording
	rec, err := s.RecordingManager.StartRecording(sessionID, agentID, uid)
	if err != nil {
		writeErr(w, 503, "recording_failed", err.Error())
		return
	}

	// Save recording metadata to database
	recordingID := rec.ID
	_, err = s.Store.DB.Exec(r.Context(), `
		INSERT INTO remote_session_recordings 
		(id, session_id, agent_id, recorded_by, storage_backend, storage_bucket, storage_key_prefix, 
		 chunk_duration_seconds, mime_type, video_codec, audio_codec, status)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9, $10, $11, 'recording')`,
		recordingID, sessionID, agentID, uid,
		rec.StorageBackend.GetStorageType(), rec.StorageBucket, rec.StorageKeyPrefix,
		int(rec.ChunkDuration.Seconds()), rec.MimeType, rec.VideoCodec, rec.AudioCodec)
	if err != nil {
		// Try to stop the recording
		_ = rec.Stop()
		s.RecordingManager.CleanupCompleted()
		s.internalErr(w, r, err)
		return
	}

	// Audit log
	s.audit(r, uid, "recording.start", "remote_session_recording", recordingID, "ok", map[string]any{
		"session_id": sessionID, "agent_id": agentID,
	})

	writeJSON(w, 200, map[string]any{
		"ok":           true,
		"recording_id": recordingID,
		"session_id":   sessionID,
		"status":       "recording",
		"message":      "Nagranie rozpoczęte",
	})
}

// handleRemoteRecordingStop godoc
// @Summary Stop recording a remote desktop session
// @Description Stop recording video/audio of a remote desktop session.
// @Tags Remote Desktop Recording
// @Security CookieAuth
// @Produce json
// @Param id path string true "Recording ID (UUID)" format(uuid)
// @Success 200 {object} RemoteRecordingStopResponse
// @Failure 401 {object} map[string]string "Unauthorized"
// @Failure 404 {object} map[string]string "Recording not found"
// @Failure 409 {object} map[string]string "Recording not active"
// @Router /remote/recordings/{id}/stop [post]
func (s *Server) handleRemoteRecordingStop(w http.ResponseWriter, r *http.Request) {
	recordingID := chi.URLParam(r, "id")
	if !reUUID.MatchString(recordingID) {
		writeErr(w, 404, "not_found", "Nie znaleziono nagrania.")
		return
	}

	if current(r) == nil {
		writeErr(w, 401, "unauthorized", "Wymagane zalogowanie.")
		return
	}

	rec, ok := s.RecordingManager.GetRecording(recordingID)
	if !ok {
		writeErr(w, 404, "not_found", "Nie znaleziono nagrania.")
		return
	}

	// Verify user has access to this recording's session
	if !s.remoteSessionVisible(w, r, rec.SessionID) {
		return
	}

	err := rec.Stop()
	if err != nil {
		writeErr(w, 409, "bad_state", err.Error())
		return
	}

	// Update database
	_, err = s.Store.DB.Exec(r.Context(), `
		UPDATE remote_session_recordings 
		SET status='completed', ended_at=now(), duration_seconds=$2, total_size_bytes=$3, updated_at=now()
		WHERE id=$1::uuid`,
		recordingID, rec.DurationSeconds, rec.TotalSizeBytes)
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	
	uidStr := current(r).User.ID
	s.audit(r, uidStr, "recording.stop", "remote_session_recording", recordingID, "ok", map[string]any{
		"session_id": rec.SessionID, "duration": rec.DurationSeconds, "size": rec.TotalSizeBytes,
	})

	writeJSON(w, 200, map[string]any{
		"ok":            true,
		"recording_id":  recordingID,
		"status":        "completed",
		"duration_sec":  rec.DurationSeconds,
		"size_bytes":    rec.TotalSizeBytes,
		"message":       "Nagranie zakończone",
	})
}

// handleRemoteRecordingStatus godoc
// @Summary Get recording status
// @Description Get the current status of a recording.
// @Tags Remote Desktop Recording
// @Security CookieAuth
// @Produce json
// @Param id path string true "Recording ID (UUID)" format(uuid)
// @Success 200 {object} RemoteRecordingStatusResponse
// @Failure 401 {object} map[string]string "Unauthorized"
// @Failure 404 {object} map[string]string "Recording not found"
// @Router /remote/recordings/{id}/status [get]
func (s *Server) handleRemoteRecordingStatus(w http.ResponseWriter, r *http.Request) {
	recordingID := chi.URLParam(r, "id")
	if !reUUID.MatchString(recordingID) {
		writeErr(w, 404, "not_found", "Nie znaleziono nagrania.")
		return
	}

	if current(r) == nil {
		writeErr(w, 401, "unauthorized", "Wymagane zalogowanie.")
		return
	}

	// Check in-memory first
	if rec, ok := s.RecordingManager.GetRecording(recordingID); ok {
		if !s.remoteSessionVisible(w, r, rec.SessionID) {
			return
		}
		writeJSON(w, 200, rec.GetStatus())
		return
	}

	// Fallback to database
	var sessionID, agentID, recordedBy, storageBackend, storageBucket, storageKeyPrefix, mimeType, videoCodec, audioCodec, status, errorMsg string
	var startedAt, endedAt *time.Time
	var durationSeconds int
	var chunkDurationSeconds int
	var totalSizeBytes int64

	err := s.Store.DB.QueryRow(r.Context(), `
		SELECT session_id::text, agent_id::text, recorded_by::text, storage_backend, storage_bucket, 
			   storage_key_prefix, chunk_duration_seconds, mime_type, video_codec, audio_codec,
			   total_size_bytes, status, error_message, started_at, ended_at, duration_seconds
		FROM remote_session_recordings WHERE id=$1::uuid`, recordingID).
		Scan(&sessionID, &agentID, &recordedBy, &storageBackend, &storageBucket,
			&storageKeyPrefix, &chunkDurationSeconds, &mimeType, &videoCodec, &audioCodec,
			&totalSizeBytes, &status, &errorMsg, &startedAt, &endedAt, &durationSeconds)

	if err == pgx.ErrNoRows {
		writeErr(w, 404, "not_found", "Nie znaleziono nagrania.")
		return
	}
	if err != nil {
		s.internalErr(w, r, err)
		return
	}

	// Verify access
	if !s.remoteSessionVisible(w, r, sessionID) {
		return
	}

	var endedAtStr *string
	if endedAt != nil {
		s := endedAt.Format(time.RFC3339)
		endedAtStr = &s
	}

	writeJSON(w, 200, map[string]any{
		"id":                   recordingID,
		"session_id":           sessionID,
		"agent_id":             agentID,
		"recorded_by":          recordedBy,
		"started_at":           startedAt.Format(time.RFC3339),
		"ended_at":             endedAtStr,
		"duration_seconds":     durationSeconds,
		"storage_backend":      storageBackend,
		"storage_bucket":       storageBucket,
		"storage_key_prefix":   storageKeyPrefix,
		"chunk_duration_sec":   chunkDurationSeconds,
		"mime_type":            mimeType,
		"video_codec":          videoCodec,
		"audio_codec":          audioCodec,
		"total_size_bytes":     totalSizeBytes,
		"status":               status,
		"error_message":        errorMsg,
	})
}

// handleRemoteRecordingList godoc
// @Summary List recordings
// @Description List all recordings with optional filters.
// @Tags Remote Desktop Recording
// @Security CookieAuth
// @Produce json
// @Param session_id query string false "Filter by session ID"
// @Param agent_id query string false "Filter by agent ID"
// @Param recorded_by query string false "Filter by user ID"
// @Param status query string false "Filter by status (recording, completed, failed, partial)"
// @Param limit query integer false "Limit results" default(50)
// @Param offset query integer false "Offset for pagination" default(0)
// @Success 200 {object} RemoteRecordingListResponse
// @Failure 401 {object} map[string]string "Unauthorized"
// @Router /remote/recordings [get]
func (s *Server) handleRemoteRecordingList(w http.ResponseWriter, r *http.Request) {
	if current(r) == nil {
		writeErr(w, 401, "unauthorized", "Wymagane zalogowanie.")
		return
	}

	// Build query with filters
	query := `
		SELECT id::text, session_id::text, agent_id::text, recorded_by::text, 
			   storage_backend, storage_bucket, storage_key_prefix, chunk_duration_seconds,
			   mime_type, video_codec, audio_codec, total_size_bytes, status, error_message,
			   started_at, ended_at, duration_seconds
		FROM remote_session_recordings
		WHERE 1=1
	`
	args := []any{}
	argIdx := 1

	if sessionID := r.URL.Query().Get("session_id"); sessionID != "" {
		if !s.remoteSessionVisible(w, r, sessionID) {
			return
		}
		query += fmt.Sprintf(" AND session_id=$%d::uuid", argIdx)
		args = append(args, sessionID)
		argIdx++
	}
	if agentID := r.URL.Query().Get("agent_id"); agentID != "" {
		if ok, err := s.agentVisible(r, agentID); err != nil || !ok {
			writeErr(w, 404, "not_found", "Nie znaleziono agenta.")
			return
		}
		query += fmt.Sprintf(" AND agent_id=$%d::uuid", argIdx)
		args = append(args, agentID)
		argIdx++
	}
	if recordedBy := r.URL.Query().Get("recorded_by"); recordedBy != "" {
		query += fmt.Sprintf(" AND recorded_by=$%d::uuid", argIdx)
		args = append(args, recordedBy)
		argIdx++
	}
	if status := r.URL.Query().Get("status"); status != "" {
		query += fmt.Sprintf(" AND status=$%d", argIdx)
		args = append(args, status)
		argIdx++
	}

	query += " ORDER BY started_at DESC"

	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		if v, err := strconv.Atoi(l); err == nil && v > 0 && v <= 200 {
			limit = v
		}
	}
	query += fmt.Sprintf(" LIMIT $%d", argIdx)
	args = append(args, limit)
	argIdx++

	offset := 0
	if o := r.URL.Query().Get("offset"); o != "" {
		if v, err := strconv.Atoi(o); err == nil && v >= 0 {
			offset = v
		}
	}
	query += fmt.Sprintf(" OFFSET $%d", argIdx)
	args = append(args, offset)

	rows, err := s.Store.DB.Query(r.Context(), query, args...)
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	defer rows.Close()

	var recordings []map[string]any
	for rows.Next() {
		var id, sessionID, agentID, recordedBy, storageBackend, storageBucket, storageKeyPrefix, mimeType, videoCodec, audioCodec, status, errorMsg string
		var startedAt, endedAt *time.Time
		var durationSeconds, chunkDurationSeconds int
		var totalSizeBytes int64

		err := rows.Scan(&id, &sessionID, &agentID, &recordedBy, &storageBackend, &storageBucket,
			&storageKeyPrefix, &chunkDurationSeconds, &mimeType, &videoCodec, &audioCodec,
			&totalSizeBytes, &status, &errorMsg, &startedAt, &endedAt, &durationSeconds)
		if err != nil {
			s.internalErr(w, r, err)
			return
		}

		var endedAtStr *string
		if endedAt != nil {
			s := endedAt.Format(time.RFC3339)
			endedAtStr = &s
		}

		recordings = append(recordings, map[string]any{
			"id":                   id,
			"session_id":           sessionID,
			"agent_id":             agentID,
			"recorded_by":          recordedBy,
			"started_at":           startedAt.Format(time.RFC3339),
			"ended_at":             endedAtStr,
			"duration_seconds":     durationSeconds,
			"storage_backend":      storageBackend,
			"storage_bucket":       storageBucket,
			"storage_key_prefix":   storageKeyPrefix,
			"chunk_duration_sec":   chunkDurationSeconds,
			"mime_type":            mimeType,
			"video_codec":          videoCodec,
			"audio_codec":          audioCodec,
			"total_size_bytes":     totalSizeBytes,
			"status":               status,
			"error_message":        errorMsg,
		})
	}

	// Get total count
	countQuery := `
		SELECT COUNT(*) FROM remote_session_recordings WHERE 1=1
	`
	countArgs := []any{}
	countArgIdx := 1
	if sessionID := r.URL.Query().Get("session_id"); sessionID != "" {
		countQuery += fmt.Sprintf(" AND session_id=$%d::uuid", countArgIdx)
		countArgs = append(countArgs, sessionID)
		countArgIdx++
	}
	if agentID := r.URL.Query().Get("agent_id"); agentID != "" {
		countQuery += fmt.Sprintf(" AND agent_id=$%d::uuid", countArgIdx)
		countArgs = append(countArgs, agentID)
		countArgIdx++
	}
	if recordedBy := r.URL.Query().Get("recorded_by"); recordedBy != "" {
		countQuery += fmt.Sprintf(" AND recorded_by=$%d::uuid", countArgIdx)
		countArgs = append(countArgs, recordedBy)
		countArgIdx++
	}
	if status := r.URL.Query().Get("status"); status != "" {
		countQuery += fmt.Sprintf(" AND status=$%d", countArgIdx)
		countArgs = append(countArgs, status)
		countArgIdx++
	}

	var total int
	err = s.Store.DB.QueryRow(r.Context(), countQuery, countArgs...).Scan(&total)
	if err != nil {
		s.internalErr(w, r, err)
		return
	}

	writeJSON(w, 200, map[string]any{
		"recordings": recordings,
		"total":      total,
	})
}

// handleRemoteRecordingDownload godoc
// @Summary Get presigned download URL for recording
// @Description Get a presigned URL to download a recording.
// @Tags Remote Desktop Recording
// @Security CookieAuth
// @Produce json
// @Param id path string true "Recording ID (UUID)" format(uuid)
// @Param expiry query integer false "URL expiry in seconds" default(3600)
// @Success 200 {object} RemoteRecordingDownloadResponse
// @Failure 401 {object} map[string]string "Unauthorized"
// @Failure 404 {object} map[string]string "Recording not found"
// @Router /remote/recordings/{id}/download [get]
func (s *Server) handleRemoteRecordingDownload(w http.ResponseWriter, r *http.Request) {
	recordingID := chi.URLParam(r, "id")
	if !reUUID.MatchString(recordingID) {
		writeErr(w, 404, "not_found", "Nie znaleziono nagrania.")
		return
	}

	if current(r) == nil {
		writeErr(w, 401, "unauthorized", "Wymagane zalogowanie.")
		return
	}

	rec, ok := s.RecordingManager.GetRecording(recordingID)
	if !ok {
		// Try to get from database and create a temporary recording object for URL generation
		var sessionID, storageBackend, storageBucket, storageKeyPrefix string
		err := s.Store.DB.QueryRow(r.Context(), `
			SELECT session_id::text, storage_backend, storage_bucket, storage_key_prefix
			FROM remote_session_recordings WHERE id=$1::uuid`, recordingID).
			Scan(&sessionID, &storageBackend, &storageBucket, &storageKeyPrefix)
		if err == pgx.ErrNoRows {
			writeErr(w, 404, "not_found", "Nie znaleziono nagrania.")
			return
		}
		if err != nil {
			s.internalErr(w, r, err)
			return
		}
		if !s.remoteSessionVisible(w, r, sessionID) {
			return
		}
		writeErr(w, 503, "unavailable", "Nagranie nie jest dostępne do pobrania (zakończone nagranie wymaga odtworzenia z bazy).")
		return
	}

	if !s.remoteSessionVisible(w, r, rec.SessionID) {
		return
	}

	expiry := 3600 * time.Second
	if e := r.URL.Query().Get("expiry"); e != "" {
		if v, err := strconv.Atoi(e); err == nil && v > 0 && v <= 86400 {
			expiry = time.Duration(v) * time.Second
		}
	}

	url, err := rec.GetPresignedDownloadURL(expiry)
	if err != nil {
		s.internalErr(w, r, err)
		return
	}

	writeJSON(w, 200, map[string]any{
		"url":    url,
		"expiry": int64(expiry.Seconds()),
	})
}

// handleRemoteRecordingPlayback godoc
// @Summary Get streaming playback URL for recording
// @Description Get a presigned URL for streaming playback of a recording.
// @Tags Remote Desktop Recording
// @Security CookieAuth
// @Produce json
// @Param id path string true "Recording ID (UUID)" format(uuid)
// @Param expiry query integer false "URL expiry in seconds" default(3600)
// @Success 200 {object} RemoteRecordingPlaybackResponse
// @Failure 401 {object} map[string]string "Unauthorized"
// @Failure 404 {object} map[string]string "Recording not found"
// @Router /remote/recordings/{id}/playback [get]
func (s *Server) handleRemoteRecordingPlayback(w http.ResponseWriter, r *http.Request) {
	recordingID := chi.URLParam(r, "id")
	if !reUUID.MatchString(recordingID) {
		writeErr(w, 404, "not_found", "Nie znaleziono nagrania.")
		return
	}

	if current(r) == nil {
		writeErr(w, 401, "unauthorized", "Wymagane zalogowanie.")
		return
	}

	rec, ok := s.RecordingManager.GetRecording(recordingID)
	if !ok {
		var sessionID string
		err := s.Store.DB.QueryRow(r.Context(), `
			SELECT session_id::text FROM remote_session_recordings WHERE id=$1::uuid`, recordingID).
			Scan(&sessionID)
		if err == pgx.ErrNoRows {
			writeErr(w, 404, "not_found", "Nie znaleziono nagrania.")
			return
		}
		if err != nil {
			s.internalErr(w, r, err)
			return
		}
		if !s.remoteSessionVisible(w, r, sessionID) {
			return
		}
		writeErr(w, 503, "unavailable", "Nagranie nie jest dostępne do odtwarzania.")
		return
	}

	if !s.remoteSessionVisible(w, r, rec.SessionID) {
		return
	}

	expiry := 3600 * time.Second
	if e := r.URL.Query().Get("expiry"); e != "" {
		if v, err := strconv.Atoi(e); err == nil && v > 0 && v <= 86400 {
			expiry = time.Duration(v) * time.Second
		}
	}

	url, err := rec.GetPresignedPlaybackURL(expiry)
	if err != nil {
		s.internalErr(w, r, err)
		return
	}

	writeJSON(w, 200, map[string]any{
		"url":    url,
		"expiry": int64(expiry.Seconds()),
	})
}

// handleRemoteRecordingFile godoc
// @Summary Download recording file directly (local storage)
// @Description Serve the recording file directly from local storage for download/playback.
// @Tags Remote Desktop Recording
// @Security CookieAuth
// @Produce application/octet-stream
// @Param id path string true "Recording ID (UUID)" format(uuid)
// @Success 200 {file} binary "Recording file (WebM)"
// @Failure 401 {object} map[string]string "Unauthorized"
// @Failure 404 {object} map[string]string "Recording not found"
// @Router /remote/recordings/{id}/file [get]
func (s *Server) handleRemoteRecordingFile(w http.ResponseWriter, r *http.Request) {
	recordingID := chi.URLParam(r, "id")
	if !reUUID.MatchString(recordingID) {
		writeErr(w, 404, "not_found", "Nie znaleziono nagrania.")
		return
	}

	if current(r) == nil {
		writeErr(w, 401, "unauthorized", "Wymagane zalogowanie.")
		return
	}

	// Get recording metadata from database
	var sessionID, storageBackend, storageKeyPrefix, status string
	var totalSize int64
	err := s.Store.DB.QueryRow(r.Context(), `
		SELECT session_id::text, storage_backend, storage_key_prefix, status, COALESCE(total_size_bytes, 0)
		FROM remote_session_recordings WHERE id=$1::uuid`, recordingID).
		Scan(&sessionID, &storageBackend, &storageKeyPrefix, &status, &totalSize)
	if err == pgx.ErrNoRows {
		writeErr(w, 404, "not_found", "Nie znaleziono nagrania.")
		return
	}
	if err != nil {
		s.internalErr(w, r, err)
		return
	}

	// Verify access
	if !s.remoteSessionVisible(w, r, sessionID) {
		return
	}

	// For S3 storage, redirect to presigned URL
	if storageBackend == "s3" {
		expiry := 3600 * time.Second
		// Try to get presigned URL from recording manager or generate directly
		url := fmt.Sprintf("/api/v1/remote/recordings/%s/download?expiry=%d", recordingID, int(expiry.Seconds()))
		http.Redirect(w, r, url, http.StatusTemporaryRedirect)
		return
	}

	// Local storage: serve file directly
	localPath := s.Cfg.RecordingLocalPath
	if localPath == "" {
		localPath = "/var/lib/arnet/recordings"
	}

	// For chunked recordings, we need to concatenate chunks or serve the playlist
	// For simplicity, serve the first chunk or generate a combined file
	// Check if there's a combined file first
	combinedPath := filepath.Join(localPath, storageKeyPrefix, "recording.webm")
	if _, err := os.Stat(combinedPath); err == nil {
		// Serve combined file
		serveRecordingFile(w, r, combinedPath, "video/webm", totalSize)
		return
	}

	// Otherwise, look for chunks and serve them as a playlist or first chunk
	chunkPattern := filepath.Join(localPath, storageKeyPrefix, "chunk_*.webm")
	matches, err := filepath.Glob(chunkPattern)
	if err != nil || len(matches) == 0 {
		writeErr(w, 404, "not_found", "Plik nagrania nie został znaleziony na dysku.")
		return
	}

	// For playback in browser, we need to serve chunks in order
	// Generate a simple WebM by concatenating chunks (works for MediaRecorder output)
	if len(matches) == 1 {
		serveRecordingFile(w, r, matches[0], "video/webm", 0)
		return
	}

	// Multiple chunks: concatenate on-the-fly and stream
	w.Header().Set("Content-Type", "video/webm")
	w.Header().Set("Content-Disposition", "inline; filename=recording-"+recordingID[:8]+".webm")
	if totalSize > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(totalSize, 10))
	}

	for _, chunkPath := range matches {
		f, err := os.Open(chunkPath)
		if err != nil {
			continue
		}
		_, _ = io.Copy(w, f)
		f.Close()
	}
}

// serveRecordingFile serves a single recording file with proper headers
func serveRecordingFile(w http.ResponseWriter, r *http.Request, path, contentType string, size int64) {
	fi, err := os.Stat(path)
	if err != nil {
		writeErr(w, 404, "not_found", "Plik nie istnieje.")
		return
	}
	if size <= 0 {
		size = fi.Size()
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	w.Header().Set("Content-Disposition", "inline; filename="+filepath.Base(path))
	w.Header().Set("Accept-Ranges", "bytes")
	http.ServeFile(w, r, path)
}

// handleRemoteRecordingDelete godoc
// @Summary Delete a recording
// @Description Delete a recording and its stored data.
// @Tags Remote Desktop Recording
// @Security CookieAuth
// @Produce json
// @Param id path string true "Recording ID (UUID)" format(uuid)
// @Success 200 {object} map[string]bool
// @Failure 401 {object} map[string]string "Unauthorized"
// @Failure 404 {object} map[string]string "Recording not found"
// @Failure 409 {object} map[string]string "Recording in progress"
// @Router /remote/recordings/{id} [delete]
func (s *Server) handleRemoteRecordingDelete(w http.ResponseWriter, r *http.Request) {
	recordingID := chi.URLParam(r, "id")
	if !reUUID.MatchString(recordingID) {
		writeErr(w, 404, "not_found", "Nie znaleziono nagrania.")
		return
	}

	if current(r) == nil {
		writeErr(w, 401, "unauthorized", "Wymagane zalogowanie.")
		return
	}

	// Check in-memory first
	if rec, ok := s.RecordingManager.GetRecording(recordingID); ok {
		if !s.remoteSessionVisible(w, r, rec.SessionID) {
			return
		}
		if rec.Status == "recording" {
			writeErr(w, 409, "in_progress", "Nie można usunąć trwającego nagrania. Najpierw zatrzymaj nagranie.")
			return
		}
		// Delete from storage
		if err := rec.StorageBackend.DeleteRecording(r.Context(), rec.StorageKeyPrefix); err != nil {
			s.internalErr(w, r, err)
			return
		}
		s.RecordingManager.CleanupCompleted()
	}

	// Delete from database
	tag, err := s.Store.DB.Exec(r.Context(), `
		DELETE FROM remote_session_recordings WHERE id=$1::uuid`, recordingID)
	if err != nil {
		s.internalErr(w, r, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, 404, "not_found", "Nie znaleziono nagrania.")
		return
	}

	s.audit(r, current(r).User.ID, "recording.delete", "remote_session_recording", recordingID, "ok", nil)

	writeJSON(w, 200, map[string]bool{"ok": true})
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
