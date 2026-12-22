package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"regexp"

	"github.com/anas-project/ANAS/internal/actionabi"
)

var ErrSeedingInput = errors.New("invalid seeding settings")
var ErrSeedTask = errors.New("completed BT task unavailable")
var seedTaskID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Settings are the only personal configuration fields this adapter writes.
// Zero disables that individual condition. Keep=false requires a condition;
// otherwise the native engine would silently continue indefinitely.
type SeedingSettings struct {
	Keep    bool    `json:"keep"`
	Ratio   float64 `json:"ratio"`
	Seconds int64   `json:"seconds"`
}

func (v SeedingSettings) Validate() error {
	if math.IsNaN(v.Ratio) || math.IsInf(v.Ratio, 0) || v.Ratio < 0 ||
		v.Seconds < 0 || v.Seconds > 9007199254740991 || (!v.Keep && v.Ratio == 0 && v.Seconds == 0) {
		return ErrSeedingInput
	}
	return nil
}

func ParseSeedingSettings(raw []byte) (SeedingSettings, error) {
	var v SeedingSettings
	if len(raw) > 1024 || actionabi.DecodeTypedObject(raw, &v) != nil || v.Validate() != nil {
		return SeedingSettings{}, ErrSeedingInput
	}
	return v, nil
}

type SeedTask struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Uploading bool   `json:"uploading"`
}
type SeedingState struct {
	Settings SeedingSettings `json:"settings"`
	Tasks    []SeedTask      `json:"tasks"`
}

func (c *Client) seedingConfig(ctx context.Context) (map[string]json.RawMessage, map[string]json.RawMessage, map[string]json.RawMessage, SeedingSettings, error) {
	infoRaw, err := c.get(ctx, "info")
	if err != nil {
		return nil, nil, nil, SeedingSettings{}, err
	}
	info, err := object(infoRaw)
	var version string
	if err != nil || field(info, "version", &version) != nil || version != engineVersion {
		return nil, nil, nil, SeedingSettings{}, ErrObservation
	}
	raw, err := c.get(ctx, "config")
	if err != nil {
		return nil, nil, nil, SeedingSettings{}, err
	}
	cfg, err := object(raw)
	if err != nil {
		return nil, nil, nil, SeedingSettings{}, err
	}
	protocols, err := object(cfg["protocolConfig"])
	if err != nil {
		return nil, nil, nil, SeedingSettings{}, err
	}
	bt, err := object(protocols["bt"])
	var v SeedingSettings
	if err != nil || field(bt, "seedKeep", &v.Keep) != nil || field(bt, "seedRatio", &v.Ratio) != nil || field(bt, "seedTime", &v.Seconds) != nil || v.Validate() != nil {
		return nil, nil, nil, SeedingSettings{}, ErrObservation
	}
	return cfg, protocols, bt, v, nil
}

// Seeding reads the original engine only. It stores no task/config replica and
// returns no token, proxy setting, arbitrary extension config or file path.
func (c *Client) Seeding(ctx context.Context) (SeedingState, error) {
	c.configMu.Lock()
	defer c.configMu.Unlock()
	_, _, _, settings, err := c.seedingConfig(ctx)
	if err != nil {
		return SeedingState{}, err
	}
	raw, err := c.get(ctx, "tasks")
	if err != nil || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return SeedingState{}, ErrObservation
	}
	var tasks []json.RawMessage
	if json.Unmarshal(raw, &tasks) != nil || len(tasks) > 1024 {
		return SeedingState{}, ErrObservation
	}
	result := SeedingState{Settings: settings, Tasks: []SeedTask{}}
	seen := map[string]bool{}
	for _, raw := range tasks {
		task, err := object(raw)
		var id, status, protocol string
		if err != nil || field(task, "id", &id) != nil || !seedTaskID.MatchString(id) || seen[id] || field(task, "status", &status) != nil || field(task, "protocol", &protocol) != nil {
			return SeedingState{}, ErrObservation
		}
		seen[id] = true
		if protocol != "bt" || status != "done" {
			continue
		}
		v, err := seedTask(raw, id)
		if err != nil {
			return SeedingState{}, err
		}
		result.Tasks = append(result.Tasks, v)
	}
	return result, nil
}

// SetSeeding serializes with Prepare and preserves every field other than
// seedKeep/seedRatio/seedTime. The browser never supplies a whole native config.
// Native fetchers capture their config on setup; this does not restart tasks.
func (c *Client) SetSeeding(ctx context.Context, v SeedingSettings) error {
	if v.Validate() != nil {
		return ErrSeedingInput
	}
	c.configMu.Lock()
	defer c.configMu.Unlock()
	cfg, protocols, bt, current, err := c.seedingConfig(ctx)
	if err != nil {
		return err
	}
	if current == v {
		return nil
	}
	bt["seedKeep"], _ = json.Marshal(v.Keep)
	bt["seedRatio"], _ = json.Marshal(v.Ratio)
	bt["seedTime"], _ = json.Marshal(v.Seconds)
	protocols["bt"], _ = json.Marshal(bt)
	cfg["protocolConfig"], _ = json.Marshal(protocols)
	body, err := json.Marshal(cfg)
	if err != nil {
		return ErrObservation
	}
	if _, err = c.request(ctx, "PUT", "config", body); err != nil {
		return err
	}
	observed, _, _, saved, err := c.seedingConfig(ctx)
	if err != nil || saved != v {
		return ErrObservation
	}
	// Exact canonical content comparison confirms managed/unrelated fields did
	// not disappear in the native whole-config write. Never roll back blindly.
	var want, got any
	after, err := json.Marshal(observed)
	if err != nil || json.Unmarshal(body, &want) != nil || json.Unmarshal(after, &got) != nil || !reflect.DeepEqual(want, got) {
		return ErrObservation
	}
	return nil
}

func seedTask(raw []byte, id string) (SeedTask, error) {
	task, err := object(raw)
	v := SeedTask{}
	var status, protocol string
	if err != nil || field(task, "id", &v.ID) != nil || v.ID != id || field(task, "status", &status) != nil || status != "done" || field(task, "protocol", &protocol) != nil || protocol != "bt" || field(task, "uploading", &v.Uploading) != nil {
		return SeedTask{}, ErrSeedTask
	}
	meta, err := object(task["meta"])
	if err != nil {
		return SeedTask{}, ErrObservation
	}
	opts, err := object(meta["opts"])
	if err != nil {
		return SeedTask{}, ErrObservation
	}
	if name, ok := opts["name"]; ok {
		if json.Unmarshal(name, &v.Name) != nil || len(v.Name) > 4096 {
			return SeedTask{}, ErrObservation
		}
	}
	if v.Name == "" {
		v.Name = id
	}
	return v, nil
}

func ValidSeedTaskID(id string) bool { return seedTaskID.MatchString(id) }

// StopSeed targets only an existing completed BT task on this fixed socket.
// A repeated confirmed stop is harmless; no delete or host stop is performed.
func (c *Client) StopSeed(ctx context.Context, id string) error {
	if !ValidSeedTaskID(id) {
		return ErrSeedingInput
	}
	raw, err := c.get(ctx, "tasks/"+id)
	if err != nil {
		return ErrSeedTask
	}
	before, err := seedTask(raw, id)
	if err != nil {
		return err
	}
	if !before.Uploading {
		return nil
	}
	if _, err = c.request(ctx, "PUT", "tasks/"+id+"/pause", nil); err != nil {
		return err
	}
	raw, err = c.get(ctx, "tasks/"+id)
	if err != nil {
		return err
	}
	after, err := seedTask(raw, id)
	if err != nil || after.Uploading {
		return ErrObservation
	}
	return nil
}
