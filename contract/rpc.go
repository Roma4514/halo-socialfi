package contract

import (
"encoding/hex"
"encoding/json"
"log"
"math/rand"
"net/http"
"strconv"
)

type haloProfileOut struct {
Address       string `json:"address"`
Handle        string `json:"handle"`
Bio           string `json:"bio"`
CreatedHeight uint64 `json:"createdHeight"`
TotalBacking  uint64 `json:"totalBacking"`
}

type haloBackingOut struct {
Id          uint64 `json:"id"`
Backer      string `json:"backer"`
Target      string `json:"target"`
Amount      uint64 `json:"amount"`
StartHeight uint64 `json:"startHeight"`
}

func haloWriteJSON(w http.ResponseWriter, code int, payload any) {
w.Header().Set("Content-Type", "application/json")
w.WriteHeader(code)
_ = json.NewEncoder(w).Encode(payload)
}

func haloParseHeight(r *http.Request) uint64 {
s := r.URL.Query().Get("height")
if s == "" {
return 0
}
h, err := strconv.ParseUint(s, 10, 64)
if err != nil {
return 0
}
return h
}

func (p *Plugin) handleProfiles(w http.ResponseWriter, r *http.Request) {
height := haloParseHeight(r)
addrHex := r.URL.Query().Get("address")

var read *PluginStateReadRequest
if addrHex != "" {
addrBytes, err := hex.DecodeString(addrHex)
if err != nil {
haloWriteJSON(w, http.StatusBadRequest, map[string]any{"error": "bad address hex"})
return
}
kr := &PluginKeyRead{QueryId: rand.Uint64(), Key: KeyForProfile(addrBytes)}
keys := []*PluginKeyRead{kr}
read = &PluginStateReadRequest{Keys: keys}
} else {
rr := &PluginRangeRead{QueryId: rand.Uint64(), Prefix: ProfilePrefix(), Limit: 10000}
ranges := []*PluginRangeRead{rr}
read = &PluginStateReadRequest{Ranges: ranges}
}

resp, qerr := p.QueryState(height, read)
if qerr != nil {
haloWriteJSON(w, http.StatusInternalServerError, map[string]any{"error": qerr.Error()})
return
}
if resp == nil {
haloWriteJSON(w, http.StatusInternalServerError, map[string]any{"error": "nil response"})
return
}
if resp.Error != nil {
haloWriteJSON(w, http.StatusInternalServerError, map[string]any{"error": resp.Error.Error()})
return
}

out := make([]haloProfileOut, 0)
for _, res := range resp.Results {
for _, e := range res.Entries {
if len(e.Value) == 0 {
continue
}
var pr Profile
if uerr := Unmarshal(e.Value, &pr); uerr != nil {
continue
}
out = append(out, haloProfileOut{
Address:       hex.EncodeToString(pr.Address),
Handle:        pr.Handle,
Bio:           pr.Bio,
CreatedHeight: pr.CreatedHeight,
TotalBacking:  pr.TotalBacking,
})
}
}
haloWriteJSON(w, http.StatusOK, map[string]any{"profiles": out, "count": len(out), "height": height})
}

func (p *Plugin) handleBackings(w http.ResponseWriter, r *http.Request) {
height := haloParseHeight(r)
idStr := r.URL.Query().Get("id")

var read *PluginStateReadRequest
if idStr != "" {
id, err := strconv.ParseUint(idStr, 10, 64)
if err != nil {
haloWriteJSON(w, http.StatusBadRequest, map[string]any{"error": "bad id"})
return
}
kr := &PluginKeyRead{QueryId: rand.Uint64(), Key: KeyForBacking(id)}
keys := []*PluginKeyRead{kr}
read = &PluginStateReadRequest{Keys: keys}
} else {
rr := &PluginRangeRead{QueryId: rand.Uint64(), Prefix: BackingPrefix(), Limit: 10000}
ranges := []*PluginRangeRead{rr}
read = &PluginStateReadRequest{Ranges: ranges}
}

resp, qerr := p.QueryState(height, read)
if qerr != nil {
haloWriteJSON(w, http.StatusInternalServerError, map[string]any{"error": qerr.Error()})
return
}
if resp == nil {
haloWriteJSON(w, http.StatusInternalServerError, map[string]any{"error": "nil response"})
return
}
if resp.Error != nil {
haloWriteJSON(w, http.StatusInternalServerError, map[string]any{"error": resp.Error.Error()})
return
}

out := make([]haloBackingOut, 0)
for _, res := range resp.Results {
for _, e := range res.Entries {
if len(e.Value) == 0 {
continue
}
var b Backing
if uerr := Unmarshal(e.Value, &b); uerr != nil {
continue
}
out = append(out, haloBackingOut{
Id:          b.Id,
Backer:      hex.EncodeToString(b.Backer),
Target:      hex.EncodeToString(b.Target),
Amount:      b.Amount,
StartHeight: b.StartHeight,
})
}
}
haloWriteJSON(w, http.StatusOK, map[string]any{"backings": out, "count": len(out), "height": height})
}

func (p *Plugin) StartRPCServer() {
addr := p.config.RPCAddress
if addr == "" {
log.Println("plugin RPC server disabled (no rpcAddress configured)")
return
}
mux := http.NewServeMux()
mux.HandleFunc("/v1/query/profiles", p.handleProfiles)
mux.HandleFunc("/v1/query/backings", p.handleBackings)
log.Printf("plugin RPC server (%s) listening on %s with Halo routes", PluginBuild, addr)
if err := http.ListenAndServe(addr, mux); err != nil {
log.Printf("plugin RPC server error: %v", err)
}
}
