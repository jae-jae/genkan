package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Plugin limits.
const (
	MaxPluginSource = 512 << 10 // bytes of source per plugin
	maxPlugins      = 50
	maxWidgets      = 200
	maxConfigJSON   = 16 << 10 // serialized size of one config object
)

// PluginWallpaperDir is the sub directory of uploads/ that holds downloaded
// plugin wallpapers (served through /uploads/plugin-wallpapers/<name>).
const PluginWallpaperDir = "plugin-wallpapers"

var (
	pluginIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,39}$`)
	sourceIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)
)

// ValidPluginID reports whether id is a legal plugin id (also a safe file name).
func ValidPluginID(id string) bool { return pluginIDRe.MatchString(id) }

// ValidSourceID reports whether id is a legal wallpaper/widget/schedule id.
func ValidSourceID(id string) bool { return sourceIDRe.MatchString(id) }

// Plugin is the stored state of an installed plugin. The source lives in
// <data>/plugins/<id>.<lang>, never in genkan.json.
type Plugin struct {
	ID          string         `json:"id"`
	Enabled     bool           `json:"enabled"`
	Lang        string         `json:"lang,omitempty"` // "js" (default) | "ts"
	Config      map[string]any `json:"config"`
	InstalledAt string         `json:"installed_at"`
	UpdatedAt   string         `json:"updated_at"`
	SourceURL   string         `json:"source_url"`

	// Rev changes whenever the source is replaced (in memory only); the
	// plugin manager uses it to invalidate compiled modules.
	Rev uint64 `json:"-"`
}

// WidgetInstance is one placed widget of a plugin.
type WidgetInstance struct {
	ID            string         `json:"id"`
	Plugin        string         `json:"plugin"`
	Widget        string         `json:"widget"`
	WorkspaceID   string         `json:"workspace_id"`
	Config        map[string]any `json:"config"`
	Sort          int            `json:"sort"`
	W             int            `json:"w"` // columns 0..6 (0 = manifest size default)
	H             int            `json:"h"` // pixels, 0 = auto height, else 80..1200
	StackID       string         `json:"stack_id,omitempty"`
	StackOrder    int            `json:"stack_order,omitempty"`
	StackInterval int            `json:"stack_interval,omitempty"`
}

// Widget layout limits (docs/PLUGINS.md §11.1).
const (
	MaxWidgetW = 6
	MinWidgetH = 80
	MaxWidgetH = 1200
)

// Widget stack limits.
const (
	MaxStackSize     = 10
	MinStackInterval = 3
	MaxStackInterval = 3600
)

// ClampStackInterval limits auto-rotation interval: <= 0 means off (0), else 3..3600 s.
func ClampStackInterval(sec int) int {
	if sec <= 0 {
		return 0
	}
	if sec < MinStackInterval {
		return MinStackInterval
	}
	if sec > MaxStackInterval {
		return MaxStackInterval
	}
	return sec
}

// ClampWidgetW limits a widget width to 0..6 columns.
func ClampWidgetW(w int) int {
	if w < 0 {
		return 0
	}
	if w > MaxWidgetW {
		return MaxWidgetW
	}
	return w
}

// ClampWidgetH limits a widget height: <= 0 means auto (0), else 80..1200 px.
func ClampWidgetH(h int) int {
	if h <= 0 {
		return 0
	}
	if h < MinWidgetH {
		return MinWidgetH
	}
	if h > MaxWidgetH {
		return MaxWidgetH
	}
	return h
}

// ExportPlugin is a plugin in the portable export: state plus source, without
// secret config values.
type ExportPlugin struct {
	Plugin
	Source string `json:"source"`
}

// SecretResolver tells the store which config keys are secret: the plugin
// level keys and, per widget id of the plugin, the instance level keys.
// ok=false (unknown or broken plugin) makes exports drop that plugin's config.
type SecretResolver func(pluginID string) (pluginKeys []string, widgetKeys map[string][]string, ok bool)

// SetSecretResolver installs the resolver used by Export. Without one every
// config is dropped from exports.
func (s *Store) SetSecretResolver(fn SecretResolver) {
	s.mu.Lock()
	s.secrets = fn
	s.mu.Unlock()
}

// WidgetRef names a widget instance (and its plugin) that was removed.
type WidgetRef struct{ ID, Plugin string }

// SetWidgetsGone installs a callback that runs (outside the store lock) after
// widget instances were removed by a delete, a workspace delete or a replace
// import, so a plugin's per-instance storage can be cleared.
func (s *Store) SetWidgetsGone(fn func([]WidgetRef)) {
	s.mu.Lock()
	s.gone = fn
	s.mu.Unlock()
}

func (s *Store) widgetsGone(refs []WidgetRef) {
	if len(refs) == 0 {
		return
	}
	s.mu.RLock()
	fn := s.gone
	s.mu.RUnlock()
	if fn != nil {
		fn(refs)
	}
}

// PluginWallpaperPrefix is the file name prefix of all wallpapers a plugin downloaded.
func PluginWallpaperPrefix(pluginID string) string {
	sum := sha256.Sum256([]byte(pluginID))
	return hex.EncodeToString(sum[:])[:8] + "-"
}

// PluginSourcePrefix is the file name prefix of the wallpapers of one source.
func PluginSourcePrefix(pluginID, sourceID string) string {
	sum := sha256.Sum256([]byte(sourceID))
	return PluginWallpaperPrefix(pluginID) + hex.EncodeToString(sum[:])[:6] + "-"
}

// Helpers -------------------------------------------------------------------------

func cloneConfig(c map[string]any) map[string]any {
	if c == nil {
		return map[string]any{}
	}
	b, err := json.Marshal(c)
	if err != nil {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

// CleanConfigJSON validates that c is JSON-serializable and small, and returns a deep copy.
func cleanStoredConfig(c map[string]any) (map[string]any, error) {
	if c == nil {
		return map[string]any{}, nil
	}
	b, err := json.Marshal(c)
	if err != nil {
		return nil, invalid("config is not valid JSON")
	}
	if len(b) > maxConfigJSON {
		return nil, invalid("config is too large (max %d KiB)", maxConfigJSON>>10)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil || out == nil {
		return map[string]any{}, nil
	}
	return out, nil
}

func (s *Store) pluginsDir() string { return filepath.Join(s.dir, "plugins") }

func (s *Store) sourcePath(id, lang string) string {
	return filepath.Join(s.pluginsDir(), id+"."+lang)
}

func (s *Store) plIndex(id string) int {
	for i := range s.d.Plugins {
		if s.d.Plugins[i].ID == id {
			return i
		}
	}
	return -1
}

func (s *Store) wgIndex(id string) int {
	for i := range s.d.Widgets {
		if s.d.Widgets[i].ID == id {
			return i
		}
	}
	return -1
}

func clonePlugin(p Plugin) Plugin {
	p.Config = cloneConfig(p.Config)
	return p
}

func cloneWidget(w WidgetInstance) WidgetInstance {
	w.Config = cloneConfig(w.Config)
	return w
}

// AtomicWriteFile writes data to path via a temp file in the same directory,
// fsync and rename.
func AtomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	fail := func(err error) error {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Chmod(name, perm); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// removePluginFiles deletes a plugin's source, KV file and downloaded wallpapers (best effort).
func (s *Store) removePluginFiles(id string) {
	for _, ext := range []string{".js", ".ts", ".kv.json"} {
		_ = os.Remove(filepath.Join(s.pluginsDir(), id+ext))
	}
	dir := filepath.Join(s.dir, "uploads", PluginWallpaperDir)
	pre := PluginWallpaperPrefix(id)
	if ents, err := os.ReadDir(dir); err == nil {
		for _, e := range ents {
			if strings.HasPrefix(e.Name(), pre) {
				_ = os.Remove(filepath.Join(dir, e.Name()))
			}
		}
	}
}

func cleanSource(src, lang string) (string, error) {
	if lang == "" {
		lang = "js"
	}
	if lang != "js" && lang != "ts" {
		return "", invalid(`lang must be "js" or "ts"`)
	}
	return lang, validateSourceText(src)
}

// ValidateSourceText checks a plugin source's size and encoding.
func ValidateSourceText(src string) error { return validateSourceText(src) }

func validateSourceText(src string) error {
	if strings.TrimSpace(src) == "" {
		return invalid("plugin source is empty")
	}
	if len(src) > MaxPluginSource {
		return invalid("plugin source is too large (max %d KiB)", MaxPluginSource>>10)
	}
	if !utf8.ValidString(src) {
		return invalid("plugin source must be valid UTF-8")
	}
	return nil
}

// Reads ---------------------------------------------------------------------------

// Plugins returns copies of all installed plugins, ordered by id.
func (s *Store) Plugins() []Plugin {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Plugin, len(s.d.Plugins))
	for i, p := range s.d.Plugins {
		out[i] = clonePlugin(p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// GetPlugin returns one plugin.
func (s *Store) GetPlugin(id string) (Plugin, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if i := s.plIndex(id); i >= 0 {
		return clonePlugin(s.d.Plugins[i]), true
	}
	return Plugin{}, false
}

// PluginSource returns a plugin's source text and language.
func (s *Store) PluginSource(id string) (src, lang string, err error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	i := s.plIndex(id)
	if i < 0 {
		return "", "", notFound("plugin", id)
	}
	lang = s.d.Plugins[i].Lang
	b, err := os.ReadFile(s.sourcePath(id, lang))
	if err != nil {
		return "", lang, fmt.Errorf("read plugin source: %w", err)
	}
	return string(b), lang, nil
}

// Widgets returns copies of all widget instances in display order.
func (s *Store) Widgets() []WidgetInstance {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.widgetsLocked()
}

func (s *Store) widgetsLocked() []WidgetInstance {
	out := make([]WidgetInstance, len(s.d.Widgets))
	for i, w := range s.d.Widgets {
		out[i] = cloneWidget(w)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Sort < out[j].Sort })
	return out
}

// GetWidget returns one widget instance.
func (s *Store) GetWidget(id string) (WidgetInstance, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if i := s.wgIndex(id); i >= 0 {
		return cloneWidget(s.d.Widgets[i]), true
	}
	return WidgetInstance{}, false
}

// Plugin writes -----------------------------------------------------------------------

// PluginSave installs or updates a plugin's source.
type PluginSave struct {
	ID        string
	Source    string
	Lang      string // "js" (default) | "ts"
	SourceURL string
	Enabled   *bool // nil: keep (existing) or enable (new)
}

// SavePlugin writes the source and creates or updates the record. An existing
// plugin keeps its config, widgets and enabled state (unless in.Enabled is set).
func (s *Store) SavePlugin(in PluginSave) (Plugin, bool, error) {
	if !ValidPluginID(in.ID) {
		return Plugin{}, false, invalid("invalid plugin id %q", in.ID)
	}
	lang, err := cleanSource(in.Source, in.Lang)
	if err != nil {
		return Plugin{}, false, err
	}
	if len(in.SourceURL) > maxURL {
		return Plugin{}, false, invalid("source_url is too long")
	}
	var out Plugin
	created := false
	err = s.commit(true, func() (bool, error) {
		t := now()
		i := s.plIndex(in.ID)
		if i < 0 {
			if len(s.d.Plugins) >= maxPlugins {
				return false, conflict("too many plugins (max %d)", maxPlugins)
			}
			enabled := true
			if in.Enabled != nil {
				enabled = *in.Enabled
			}
			s.d.Plugins = append(s.d.Plugins, Plugin{ID: in.ID, Enabled: enabled, Config: map[string]any{}, InstalledAt: t})
			i = len(s.d.Plugins) - 1
			created = true
		}
		if err := AtomicWriteFile(s.sourcePath(in.ID, lang), []byte(in.Source), 0o600); err != nil {
			if created {
				s.d.Plugins = s.d.Plugins[:i]
			}
			return false, fmt.Errorf("write plugin source: %w", err)
		}
		p := &s.d.Plugins[i]
		if p.Lang != "" && p.Lang != lang {
			_ = os.Remove(s.sourcePath(in.ID, p.Lang))
		}
		p.Lang = lang
		if in.Enabled != nil {
			p.Enabled = *in.Enabled
		}
		p.UpdatedAt = t
		p.SourceURL = in.SourceURL
		s.revSeq++
		p.Rev = s.revSeq
		out = clonePlugin(*p)
		return true, nil
	})
	return out, created, err
}

// SetPluginEnabled toggles a plugin.
func (s *Store) SetPluginEnabled(id string, enabled bool) (Plugin, error) {
	var out Plugin
	err := s.commit(true, func() (bool, error) {
		i := s.plIndex(id)
		if i < 0 {
			return false, notFound("plugin", id)
		}
		s.d.Plugins[i].Enabled = enabled
		out = clonePlugin(s.d.Plugins[i])
		return true, nil
	})
	return out, err
}

// SetPluginConfig replaces a plugin's stored config (already validated by the plugin manager).
func (s *Store) SetPluginConfig(id string, cfg map[string]any) (Plugin, error) {
	cfg, err := cleanStoredConfig(cfg)
	if err != nil {
		return Plugin{}, err
	}
	var out Plugin
	err = s.commit(true, func() (bool, error) {
		i := s.plIndex(id)
		if i < 0 {
			return false, notFound("plugin", id)
		}
		s.d.Plugins[i].Config = cfg
		out = clonePlugin(s.d.Plugins[i])
		return true, nil
	})
	return out, err
}

// DeletePlugin uninstalls a plugin: its widgets, source, KV file and
// downloaded wallpapers go too, and workspaces using one of its wallpapers
// fall back to the default wallpaper.
func (s *Store) DeletePlugin(id string) error {
	return s.commit(true, func() (bool, error) {
		i := s.plIndex(id)
		if i < 0 {
			return false, notFound("plugin", id)
		}
		s.d.Plugins = append(s.d.Plugins[:i], s.d.Plugins[i+1:]...)
		s.dropPluginRefsLocked(id)
		s.removePluginFiles(id)
		return true, nil
	})
}

// dropPluginRefsLocked removes widgets of plugin id and resets wallpapers using it.
func (s *Store) dropPluginRefsLocked(id string) {
	ws := s.d.Widgets[:0]
	for _, w := range s.d.Widgets {
		if w.Plugin != id {
			ws = append(ws, w)
		}
	}
	s.d.Widgets = ws
	s.normalizeStacksLocked()
	for i := range s.d.Workspaces {
		if p, _, ok := parsePluginWallpaper(s.d.Workspaces[i].Wallpaper); ok && p == id {
			s.d.Workspaces[i].Wallpaper = DefaultWallpaper
		}
	}
}

// Widget writes --------------------------------------------------------------------------

type WidgetInput struct {
	Plugin      string         `json:"plugin"`
	Widget      string         `json:"widget"`
	WorkspaceID string         `json:"workspace_id"`
	Config      map[string]any `json:"config"`
	W           int            `json:"w"`
	H           int            `json:"h"`
	StackID     string         `json:"stack_id,omitempty"`
}

type WidgetPatch struct {
	WorkspaceID   *string         `json:"workspace_id"`
	Config        *map[string]any `json:"config"`
	Sort          *int            `json:"sort"`
	W             *int            `json:"w"`
	H             *int            `json:"h"`
	StackID       *string         `json:"stack_id"`
	StackOrder    *int            `json:"stack_order"`
	StackInterval *int            `json:"stack_interval"`
}

// WidgetStackPatch updates a widget stack's layout, order, interval, membership, or dissolves it.
type WidgetStackPatch struct {
	Order       []string `json:"order"`
	Interval    *int     `json:"interval"`
	W           *int     `json:"w"`
	H           *int     `json:"h"`
	WorkspaceID *string  `json:"workspace_id"`
	RemoveID    string   `json:"remove_id"`
	Dissolve    bool     `json:"dissolve"`
}

func clearStackFields(w *WidgetInstance) bool {
	if w.StackID == "" && w.StackOrder == 0 && w.StackInterval == 0 {
		return false
	}
	w.StackID = ""
	w.StackOrder = 0
	w.StackInterval = 0
	return true
}

func (s *Store) stackMemberIndicesLocked(stackID string) []int {
	if stackID == "" {
		return nil
	}
	var idxs []int
	for i := range s.d.Widgets {
		if s.d.Widgets[i].StackID == stackID {
			idxs = append(idxs, i)
		}
	}
	sort.SliceStable(idxs, func(a, b int) bool {
		wa, wb := s.d.Widgets[idxs[a]], s.d.Widgets[idxs[b]]
		if wa.StackOrder != wb.StackOrder {
			return wa.StackOrder < wb.StackOrder
		}
		return wa.Sort < wb.Sort
	})
	return idxs
}

// normalizeStacksLocked enforces stack invariants: stacks with <= 1 widget
// dissolve, orders are dense 0..k-1, and members share the lead's workspace,
// dimensions and clamped interval. Reports whether anything changed.
func (s *Store) normalizeStacksLocked() bool {
	changed := false
	groups := map[string][]int{}
	var orderKeys []string
	for i := range s.d.Widgets {
		w := &s.d.Widgets[i]
		if w.StackID == "" || len(w.StackID) > 64 || hasControl(w.StackID) {
			if clearStackFields(w) {
				changed = true
			}
			continue
		}
		if _, seen := groups[w.StackID]; !seen {
			orderKeys = append(orderKeys, w.StackID)
		}
		groups[w.StackID] = append(groups[w.StackID], i)
	}
	for _, sid := range orderKeys {
		idxs := groups[sid]
		if len(idxs) <= 1 {
			for _, idx := range idxs {
				if clearStackFields(&s.d.Widgets[idx]) {
					changed = true
				}
			}
			continue
		}
		sort.SliceStable(idxs, func(a, b int) bool {
			wa, wb := s.d.Widgets[idxs[a]], s.d.Widgets[idxs[b]]
			if wa.StackOrder != wb.StackOrder {
				return wa.StackOrder < wb.StackOrder
			}
			return wa.Sort < wb.Sort
		})
		if len(idxs) > MaxStackSize {
			for _, idx := range idxs[MaxStackSize:] {
				if clearStackFields(&s.d.Widgets[idx]) {
					changed = true
				}
			}
			idxs = idxs[:MaxStackSize]
		}
		lead := s.d.Widgets[idxs[0]]
		ws := lead.WorkspaceID
		ww := ClampWidgetW(lead.W)
		wh := ClampWidgetH(lead.H)
		iv := ClampStackInterval(lead.StackInterval)
		for order, idx := range idxs {
			w := &s.d.Widgets[idx]
			if w.StackOrder != order {
				w.StackOrder = order
				changed = true
			}
			if w.WorkspaceID != ws {
				w.WorkspaceID = ws
				changed = true
			}
			if w.W != ww {
				w.W = ww
				changed = true
			}
			if w.H != wh {
				w.H = wh
				changed = true
			}
			if w.StackInterval != iv {
				w.StackInterval = iv
				changed = true
			}
		}
	}
	return changed
}

func (s *Store) checkWidgetWorkspace(ws string) error {
	if ws != "" && s.wsIndex(ws) < 0 {
		return notFound("workspace", ws)
	}
	return nil
}

func (s *Store) CreateWidget(in WidgetInput) (WidgetInstance, error) {
	cfg, err := cleanStoredConfig(in.Config)
	if err != nil {
		return WidgetInstance{}, err
	}
	if !ValidSourceID(in.Widget) {
		return WidgetInstance{}, invalid("invalid widget id %q", in.Widget)
	}
	var w WidgetInstance
	err = s.commit(true, func() (bool, error) {
		if s.plIndex(in.Plugin) < 0 {
			return false, notFound("plugin", in.Plugin)
		}
		if err := s.checkWidgetWorkspace(in.WorkspaceID); err != nil {
			return false, err
		}
		if len(s.d.Widgets) >= maxWidgets {
			return false, conflict("too many widgets (max %d)", maxWidgets)
		}
		ws := in.WorkspaceID
		ww, wh := ClampWidgetW(in.W), ClampWidgetH(in.H)
		var stackOrder, stackInterval int
		if in.StackID != "" {
			members := s.stackMemberIndicesLocked(in.StackID)
			if len(members) == 0 {
				return false, notFound("stack", in.StackID)
			}
			if len(members) >= MaxStackSize {
				return false, conflict("stack has too many widgets (max %d)", MaxStackSize)
			}
			lead := s.d.Widgets[members[0]]
			ws = lead.WorkspaceID
			ww, wh = lead.W, lead.H
			stackInterval = lead.StackInterval
			stackOrder = len(members)
		}
		next := 0
		for _, x := range s.d.Widgets {
			if x.Sort >= next {
				next = x.Sort + 1
			}
		}
		w = WidgetInstance{
			ID: NewID(), Plugin: in.Plugin, Widget: in.Widget, WorkspaceID: ws,
			Config: cfg, Sort: next, W: ww, H: wh,
			StackID: in.StackID, StackOrder: stackOrder, StackInterval: stackInterval,
		}
		s.d.Widgets = append(s.d.Widgets, w)
		w = cloneWidget(w)
		return true, nil
	})
	return w, err
}

func (s *Store) UpdateWidget(id string, p WidgetPatch) (WidgetInstance, error) {
	var cfg map[string]any
	if p.Config != nil {
		var err error
		if cfg, err = cleanStoredConfig(*p.Config); err != nil {
			return WidgetInstance{}, err
		}
	}
	var out WidgetInstance
	err := s.commit(true, func() (bool, error) {
		i := s.wgIndex(id)
		if i < 0 {
			return false, notFound("widget", id)
		}
		if p.WorkspaceID != nil {
			if err := s.checkWidgetWorkspace(*p.WorkspaceID); err != nil {
				return false, err
			}
		}
		if p.StackID != nil && *p.StackID != "" && *p.StackID != s.d.Widgets[i].StackID {
			targetMembers := s.stackMemberIndicesLocked(*p.StackID)
			if len(targetMembers) == 0 {
				return false, notFound("stack", *p.StackID)
			}
			if len(targetMembers) >= MaxStackSize {
				return false, conflict("stack has too many widgets (max %d)", MaxStackSize)
			}
		}
		w := &s.d.Widgets[i]
		if p.Config != nil {
			w.Config = cfg
		}
		if p.Sort != nil {
			w.Sort = *p.Sort
		}
		if p.StackID != nil {
			if *p.StackID == "" {
				clearStackFields(w)
			} else if *p.StackID != w.StackID {
				targetMembers := s.stackMemberIndicesLocked(*p.StackID)
				lead := s.d.Widgets[targetMembers[0]]
				w.StackID = *p.StackID
				w.WorkspaceID = lead.WorkspaceID
				w.W = lead.W
				w.H = lead.H
				w.StackInterval = lead.StackInterval
				w.StackOrder = len(targetMembers)
			}
		}
		if w.StackID != "" {
			members := s.stackMemberIndicesLocked(w.StackID)
			if p.WorkspaceID != nil {
				for _, idx := range members {
					s.d.Widgets[idx].WorkspaceID = *p.WorkspaceID
				}
			}
			if p.W != nil {
				ww := ClampWidgetW(*p.W)
				for _, idx := range members {
					s.d.Widgets[idx].W = ww
				}
			}
			if p.H != nil {
				wh := ClampWidgetH(*p.H)
				for _, idx := range members {
					s.d.Widgets[idx].H = wh
				}
			}
			if p.StackInterval != nil {
				iv := ClampStackInterval(*p.StackInterval)
				for _, idx := range members {
					s.d.Widgets[idx].StackInterval = iv
				}
			}
			if p.StackOrder != nil {
				others := make([]int, 0, len(members)-1)
				for _, idx := range members {
					if idx != i {
						others = append(others, idx)
					}
				}
				pos := *p.StackOrder
				if pos < 0 {
					pos = 0
				}
				if pos > len(others) {
					pos = len(others)
				}
				reordered := make([]int, 0, len(members))
				reordered = append(reordered, others[:pos]...)
				reordered = append(reordered, i)
				reordered = append(reordered, others[pos:]...)
				for order, idx := range reordered {
					s.d.Widgets[idx].StackOrder = order
				}
			}
		} else {
			if p.WorkspaceID != nil {
				w.WorkspaceID = *p.WorkspaceID
			}
			if p.W != nil {
				w.W = ClampWidgetW(*p.W)
			}
			if p.H != nil {
				w.H = ClampWidgetH(*p.H)
			}
		}
		s.normalizeStacksLocked()
		out = cloneWidget(s.d.Widgets[i])
		return true, nil
	})
	return out, err
}

func (s *Store) DeleteWidget(id string) error {
	var gone []WidgetRef
	err := s.commit(true, func() (bool, error) {
		i := s.wgIndex(id)
		if i < 0 {
			return false, notFound("widget", id)
		}
		gone = []WidgetRef{{ID: id, Plugin: s.d.Widgets[i].Plugin}}
		s.d.Widgets = append(s.d.Widgets[:i], s.d.Widgets[i+1:]...)
		s.normalizeStacksLocked()
		return true, nil
	})
	if err == nil {
		s.widgetsGone(gone)
	}
	return err
}

// StackSize is the size a new or merged stack takes. W and H override the
// target's own size (<= 0 = not given, else clamped); DefaultW is the width to
// store when neither W nor the target has an explicit one.
type StackSize struct {
	W, H     int
	DefaultW int
}

// StackWidgets stacks sourceID (or its stack) onto targetID (or its stack),
// returning the resulting stack_id and all stack members in stack_order. Every
// member is stored with the target's size, so it keeps it when it leaves.
func (s *Store) StackWidgets(sourceID, targetID string, size StackSize) (string, []WidgetInstance, error) {
	var stackID string
	var out []WidgetInstance
	err := s.commit(true, func() (bool, error) {
		si := s.wgIndex(sourceID)
		if si < 0 {
			return false, notFound("widget", sourceID)
		}
		ti := s.wgIndex(targetID)
		if ti < 0 {
			return false, notFound("widget", targetID)
		}
		if sourceID == targetID {
			return false, invalid("cannot stack a widget with itself")
		}
		source := s.d.Widgets[si]
		target := s.d.Widgets[ti]
		if target.StackID != "" && target.StackID == source.StackID {
			return false, invalid("widgets are already in the same stack")
		}
		targetIdxs := []int{ti}
		if target.StackID != "" {
			targetIdxs = s.stackMemberIndicesLocked(target.StackID)
		}
		sourceIdxs := []int{si}
		if source.StackID != "" {
			sourceIdxs = s.stackMemberIndicesLocked(source.StackID)
		}
		if len(targetIdxs)+len(sourceIdxs) > MaxStackSize {
			return false, conflict("stack has too many widgets (max %d)", MaxStackSize)
		}
		stackID = target.StackID
		if stackID == "" {
			stackID = NewID()
		}
		combined := make([]int, 0, len(targetIdxs)+len(sourceIdxs))
		combined = append(combined, targetIdxs...)
		combined = append(combined, sourceIdxs...)
		ws := target.WorkspaceID
		ww := ClampWidgetW(size.W)
		if ww == 0 {
			ww = ClampWidgetW(target.W)
		}
		if ww == 0 {
			ww = ClampWidgetW(size.DefaultW)
		}
		wh := ClampWidgetH(size.H)
		if wh == 0 {
			wh = ClampWidgetH(target.H)
		}
		iv := ClampStackInterval(target.StackInterval)
		for order, idx := range combined {
			m := &s.d.Widgets[idx]
			m.StackID = stackID
			m.StackOrder = order
			m.WorkspaceID = ws
			m.W = ww
			m.H = wh
			m.StackInterval = iv
		}
		s.normalizeStacksLocked()
		out = make([]WidgetInstance, len(combined))
		for k, idx := range combined {
			out[k] = cloneWidget(s.d.Widgets[idx])
		}
		return true, nil
	})
	return stackID, out, err
}

// UpdateStack updates a widget stack's layout, order, interval, membership, or dissolves it,
// returning the updated state of all widgets originally in the stack.
func (s *Store) UpdateStack(stackID string, p WidgetStackPatch) ([]WidgetInstance, error) {
	var out []WidgetInstance
	err := s.commit(true, func() (bool, error) {
		memberIdxs := s.stackMemberIndicesLocked(stackID)
		if len(memberIdxs) == 0 {
			return false, notFound("stack", stackID)
		}
		inStack := make(map[string]int, len(memberIdxs))
		affectedIDs := make([]string, len(memberIdxs))
		for k, idx := range memberIdxs {
			id := s.d.Widgets[idx].ID
			inStack[id] = idx
			affectedIDs[k] = id
		}
		if p.WorkspaceID != nil {
			if err := s.checkWidgetWorkspace(*p.WorkspaceID); err != nil {
				return false, err
			}
		}
		var orderIDs []string
		if len(p.Order) > 0 {
			for _, id := range p.Order {
				if _, ok := inStack[id]; !ok {
					return false, invalid("widget %s is not in stack %s", id, stackID)
				}
			}
			orderIDs = dedupe(p.Order)
		}
		if p.RemoveID != "" {
			if _, ok := inStack[p.RemoveID]; !ok {
				if s.wgIndex(p.RemoveID) < 0 {
					return false, notFound("widget", p.RemoveID)
				}
				return false, invalid("widget %s is not in stack %s", p.RemoveID, stackID)
			}
		}

		if p.WorkspaceID != nil {
			for _, idx := range memberIdxs {
				s.d.Widgets[idx].WorkspaceID = *p.WorkspaceID
			}
		}
		if p.W != nil {
			ww := ClampWidgetW(*p.W)
			for _, idx := range memberIdxs {
				s.d.Widgets[idx].W = ww
			}
		}
		if p.H != nil {
			wh := ClampWidgetH(*p.H)
			for _, idx := range memberIdxs {
				s.d.Widgets[idx].H = wh
			}
		}
		if p.Interval != nil {
			iv := ClampStackInterval(*p.Interval)
			for _, idx := range memberIdxs {
				s.d.Widgets[idx].StackInterval = iv
			}
		}
		if len(orderIDs) > 0 {
			listed := make(map[string]bool, len(orderIDs))
			reordered := make([]int, 0, len(memberIdxs))
			for _, id := range orderIDs {
				listed[id] = true
				reordered = append(reordered, inStack[id])
			}
			for _, idx := range memberIdxs {
				if !listed[s.d.Widgets[idx].ID] {
					reordered = append(reordered, idx)
				}
			}
			memberIdxs = reordered
			for order, idx := range memberIdxs {
				s.d.Widgets[idx].StackOrder = order
				affectedIDs[order] = s.d.Widgets[idx].ID
			}
		}
		if p.RemoveID != "" {
			rIdx := inStack[p.RemoveID]
			clearStackFields(&s.d.Widgets[rIdx])
			filtered := memberIdxs[:0]
			for _, idx := range memberIdxs {
				if idx != rIdx {
					filtered = append(filtered, idx)
				}
			}
			memberIdxs = filtered
		}
		if p.Dissolve && len(memberIdxs) > 0 {
			sorts := make([]int, len(memberIdxs))
			for k, idx := range memberIdxs {
				sorts[k] = s.d.Widgets[idx].Sort
			}
			sort.Ints(sorts)
			memberSet := make(map[int]bool, len(memberIdxs))
			for _, idx := range memberIdxs {
				memberSet[idx] = true
			}
			for k := 1; k < len(sorts); k++ {
				if sorts[k] <= sorts[k-1] {
					newSort := sorts[k-1] + 1
					for j := range s.d.Widgets {
						if !memberSet[j] && s.d.Widgets[j].Sort >= newSort {
							s.d.Widgets[j].Sort++
						}
					}
					for m := k; m < len(sorts); m++ {
						if sorts[m] <= sorts[m-1] {
							sorts[m]++
						}
					}
				}
			}
			for k, idx := range memberIdxs {
				s.d.Widgets[idx].Sort = sorts[k]
				clearStackFields(&s.d.Widgets[idx])
			}
		}
		s.normalizeStacksLocked()
		out = make([]WidgetInstance, 0, len(affectedIDs))
		for _, id := range affectedIDs {
			if idx := s.wgIndex(id); idx >= 0 {
				out = append(out, cloneWidget(s.d.Widgets[idx]))
			}
		}
		return true, nil
	})
	return out, err
}

func (s *Store) ReorderWidgets(ids []string) error {
	return s.commit(true, func() (bool, error) {
		var listed, rest []*int
		in := map[string]bool{}
		for _, id := range dedupe(ids) {
			i := s.wgIndex(id)
			if i < 0 {
				return false, notFound("widget", id)
			}
			in[id] = true
			listed = append(listed, &s.d.Widgets[i].Sort)
		}
		for i := range s.d.Widgets {
			if !in[s.d.Widgets[i].ID] {
				rest = append(rest, &s.d.Widgets[i].Sort)
			}
		}
		assignOrder(listed, rest)
		return true, nil
	})
}

// Wallpaper values -------------------------------------------------------------------------

// parsePluginWallpaper splits "plugin:<pluginId>/<sourceId>".
func parsePluginWallpaper(v string) (plugin, source string, ok bool) {
	rest, found := strings.CutPrefix(v, "plugin:")
	if !found {
		return "", "", false
	}
	plugin, source, found = strings.Cut(rest, "/")
	if !found || !ValidPluginID(plugin) || !ValidSourceID(source) {
		return "", "", false
	}
	return plugin, source, true
}

// Export / import hooks ---------------------------------------------------------------------

func stripKeys(cfg map[string]any, keys []string) map[string]any {
	cfg = cloneConfig(cfg)
	for _, k := range keys {
		delete(cfg, k)
	}
	return cfg
}

// exportPluginsLocked builds the portable plugin list and widgets. Secret
// values are removed using the resolver; unknown plugins export without config.
func (s *Store) exportPluginsLocked() ([]ExportPlugin, []WidgetInstance) {
	var plugins []ExportPlugin
	secretsOf := map[string]map[string][]string{} // plugin -> widget id -> keys
	known := map[string]bool{}
	for _, p := range s.d.Plugins {
		b, err := os.ReadFile(s.sourcePath(p.ID, p.Lang))
		if err != nil {
			log.Printf("export: skip plugin %s: %v", p.ID, err)
			continue
		}
		ep := ExportPlugin{Plugin: clonePlugin(p), Source: string(b)}
		var pk []string
		ok := false
		if s.secrets != nil {
			var wk map[string][]string
			pk, wk, ok = s.secrets(p.ID)
			secretsOf[p.ID] = wk
		}
		known[p.ID] = ok
		if ok {
			ep.Config = stripKeys(p.Config, pk)
		} else {
			ep.Config = map[string]any{}
		}
		plugins = append(plugins, ep)
	}
	sort.Slice(plugins, func(i, j int) bool { return plugins[i].ID < plugins[j].ID })
	var widgets []WidgetInstance
	for _, w := range s.widgetsLocked() {
		if _, ok := known[w.Plugin]; !ok {
			continue // its plugin was not exported
		}
		if known[w.Plugin] {
			w.Config = stripKeys(w.Config, secretsOf[w.Plugin][w.Widget])
		} else {
			w.Config = map[string]any{}
		}
		widgets = append(widgets, w)
	}
	return plugins, widgets
}

// cleanImportPlugins validates exported plugins.
func cleanImportPlugins(in []ExportPlugin) ([]ExportPlugin, error) {
	if len(in) > maxPlugins {
		return nil, invalid("too many plugins (max %d)", maxPlugins)
	}
	seen := map[string]bool{}
	out := make([]ExportPlugin, 0, len(in))
	for _, p := range in {
		if !ValidPluginID(p.ID) {
			return nil, invalid("invalid plugin id %q", p.ID)
		}
		if seen[p.ID] {
			return nil, invalid("duplicate plugin id %q", p.ID)
		}
		seen[p.ID] = true
		lang, err := cleanSource(p.Source, p.Lang)
		if err != nil {
			return nil, fmt.Errorf("plugin %s: %w", p.ID, err)
		}
		cfg, err := cleanStoredConfig(p.Config)
		if err != nil {
			return nil, fmt.Errorf("plugin %s: %w", p.ID, err)
		}
		if len(p.SourceURL) > maxURL {
			p.SourceURL = ""
		}
		p.Lang, p.Config = lang, cfg
		out = append(out, p)
	}
	return out, nil
}
