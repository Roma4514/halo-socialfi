package main

import (
"bytes"
"crypto/sha256"
"encoding/hex"
"encoding/json"
"fmt"
"io"
"net/http"
"os"
"strconv"
"time"

"github.com/canopy-network/go-plugin/contract"
"github.com/canopy-network/go-plugin/crypto"
bls12381 "github.com/drand/kyber-bls12381"
"github.com/drand/kyber/util/random"
"google.golang.org/protobuf/proto"
"google.golang.org/protobuf/types/known/anypb"
)

const (
queryRPC  = "http://localhost:50002"
adminRPC  = "http://localhost:50003"
pluginRPC = "http://localhost:50010"
)

const (
networkID uint64 = 1
chainID   uint64 = 1
fee       uint64 = 10000
)

type keyGroup struct {
Address    string `json:"address"`
PublicKey  string `json:"publicKey"`
PrivateKey string `json:"privateKey"`
}

func deriveAddress(pubKeyBytes []byte) string {
h := sha256.Sum256(pubKeyBytes)
return hex.EncodeToString(h[:20])
}

func postRawJSON(url, jsonBody string) ([]byte, error) {
resp, err := http.Post(url, "application/json", bytes.NewBufferString(jsonBody))
if err != nil {
return nil, err
}
defer resp.Body.Close()
respBody, err := io.ReadAll(resp.Body)
if err != nil {
return nil, err
}
if resp.StatusCode >= 400 {
return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(respBody))
}
return respBody, nil
}

func getRawJSON(url string) ([]byte, error) {
resp, err := http.Get(url)
if err != nil {
return nil, err
}
defer resp.Body.Close()
respBody, err := io.ReadAll(resp.Body)
if err != nil {
return nil, err
}
if resp.StatusCode >= 400 {
return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(respBody))
}
return respBody, nil
}

func keystoreGetKey(rpcURL, address, password string) (*keyGroup, error) {
reqBytes, _ := json.Marshal(map[string]string{"address": address, "password": password})
respBody, err := postRawJSON(rpcURL+"/v1/admin/keystore-get", string(reqBytes))
if err != nil {
return nil, err
}
var kg keyGroup
if err := json.Unmarshal(respBody, &kg); err != nil {
return nil, fmt.Errorf("parse keystore response: %v, body: %s", err, string(respBody))
}
return &kg, nil
}

func getHeight(rpcURL string) (uint64, error) {
respBody, err := postRawJSON(rpcURL+"/v1/query/height", "{}")
if err != nil {
return 0, err
}
var result struct {
Height uint64 `json:"height"`
}
if err := json.Unmarshal(respBody, &result); err != nil {
return 0, fmt.Errorf("parse height: %v", err)
}
return result.Height, nil
}

func getAccountBalance(rpcURL, address string) (uint64, error) {
reqBytes, _ := json.Marshal(map[string]string{"address": address})
respBody, err := postRawJSON(rpcURL+"/v1/query/account", string(reqBytes))
if err != nil {
return 0, err
}
var result struct {
Amount uint64 `json:"amount"`
}
if err := json.Unmarshal(respBody, &result); err != nil {
return 0, fmt.Errorf("parse account: %v", err)
}
return result.Amount, nil
}

func signAndSend(msgType, typeURL string, msgProto proto.Message, signerKey *keyGroup, height uint64) (string, error) {
txTime := uint64(time.Now().UnixMicro())

msgBytes, err := proto.Marshal(msgProto)
if err != nil {
return "", fmt.Errorf("marshal message: %v", err)
}

msgAny := &anypb.Any{TypeUrl: typeURL, Value: msgBytes}

signBytes, err := crypto.GetSignBytes(msgType, msgAny, txTime, height, fee, "", networkID, chainID)
if err != nil {
return "", fmt.Errorf("get sign bytes: %v", err)
}

privKey, err := crypto.StringToBLS12381PrivateKey(signerKey.PrivateKey)
if err != nil {
return "", fmt.Errorf("parse private key: %v", err)
}

signature := privKey.Sign(signBytes)

sig := map[string]string{
"publicKey": signerKey.PublicKey,
"signature": hex.EncodeToString(signature),
}

tx := map[string]any{
"type":          msgType,
"msgTypeUrl":    typeURL,
"msgBytes":      hex.EncodeToString(msgBytes),
"signature":     sig,
"time":          txTime,
"createdHeight": height,
"fee":           fee,
"memo":          "",
"networkID":     networkID,
"chainID":       chainID,
}

body, err := json.Marshal(tx)
if err != nil {
return "", fmt.Errorf("marshal tx: %v", err)
}

respBody, err := postRawJSON(queryRPC+"/v1/tx", string(body))
if err != nil {
return "", fmt.Errorf("post tx: %v", err)
}

var txHash string
if err := json.Unmarshal(respBody, &txHash); err != nil {
return "", fmt.Errorf("parse tx response: %v, body: %s", err, string(respBody))
}
return txHash, nil
}

func main() {
if len(os.Args) < 2 {
fmt.Println("usage: halocli <newkey|addr|send|register|back|unback> [args...]")
fmt.Println("  signer via env: HALO_PRIVKEY  OR  HALO_ADDRESS + HALO_PASSWORD")
fmt.Println("  newkey                       generate a fresh key")
fmt.Println("  addr <pubKeyHex>             derive address from a public key")
fmt.Println("  send <toAddressHex> <amount>")
fmt.Println("  register <handle> [bio]")
fmt.Println("  back <toAddressHex> <amount>")
fmt.Println("  unback <backingId>")
os.Exit(1)
}

cmd := os.Args[1]

if cmd == "newkey" {
suite := bls12381.NewBLS12381Suite()
scalar := suite.G2().Scalar().Pick(random.New())
bz, e := scalar.MarshalBinary()
if e != nil {
fmt.Printf("generate failed: %v\n", e)
os.Exit(1)
}
priv, e := crypto.BytesToBLS12381PrivateKey(bz)
if e != nil {
fmt.Printf("build key failed: %v\n", e)
os.Exit(1)
}
pubBytes := priv.PublicKey().Bytes()
fmt.Printf("HALO_ADDRESS=%s\n", deriveAddress(pubBytes))
fmt.Printf("HALO_PRIVKEY=%s\n", hex.EncodeToString(priv.Bytes()))
fmt.Printf("publicKey=%s\n", hex.EncodeToString(pubBytes))
return
}

if cmd == "addr" {
if len(os.Args) < 3 {
fmt.Println("usage: halocli addr <pubKeyHex>")
os.Exit(1)
}
pb, e := hex.DecodeString(os.Args[2])
if e != nil {
fmt.Printf("bad pubKey hex: %v\n", e)
os.Exit(1)
}
fmt.Println(deriveAddress(pb))
return
}

addr := os.Getenv("HALO_ADDRESS")
var signerKey *keyGroup

if privEnv := os.Getenv("HALO_PRIVKEY"); privEnv != "" {
priv, e := crypto.StringToBLS12381PrivateKey(privEnv)
if e != nil {
fmt.Printf("bad HALO_PRIVKEY: %v\n", e)
os.Exit(1)
}
pubBytes := priv.PublicKey().Bytes()
derived := deriveAddress(pubBytes)
if addr == "" {
addr = derived
}
signerKey = &keyGroup{Address: addr, PublicKey: hex.EncodeToString(pubBytes), PrivateKey: privEnv}
} else {
password := os.Getenv("HALO_PASSWORD")
if addr == "" || password == "" {
fmt.Println("set HALO_PRIVKEY, or HALO_ADDRESS + HALO_PASSWORD")
os.Exit(1)
}
var e error
signerKey, e = keystoreGetKey(adminRPC, addr, password)
if e != nil {
fmt.Printf("failed to load signing key (wrong address or password?): %v\n", e)
os.Exit(1)
}
}

addrBytes, err := hex.DecodeString(addr)
if err != nil {
fmt.Printf("bad address (must be hex): %v\n", err)
os.Exit(1)
}

height, err := getHeight(queryRPC)
if err != nil {
fmt.Printf("failed to get height: %v\n", err)
os.Exit(1)
}
fmt.Printf("signer: %s | height: %d\n", addr, height)

var hash string
var recipient string

switch cmd {
case "send":
if len(os.Args) < 4 {
fmt.Println("usage: halocli send <toAddressHex> <amount>")
os.Exit(1)
}
recipient = os.Args[2]
toAddr, e := hex.DecodeString(recipient)
if e != nil {
fmt.Printf("bad toAddress: %v\n", e)
os.Exit(1)
}
amount, e := strconv.ParseUint(os.Args[3], 10, 64)
if e != nil {
fmt.Printf("bad amount: %v\n", e)
os.Exit(1)
}
msg := &contract.MessageSend{FromAddress: addrBytes, ToAddress: toAddr, Amount: amount}
hash, err = signAndSend("send", "type.googleapis.com/types.MessageSend", msg, signerKey, height)
case "register":
if len(os.Args) < 3 {
fmt.Println("usage: halocli register <handle> [bio]")
os.Exit(1)
}
handle := os.Args[2]
bio := ""
if len(os.Args) > 3 {
bio = os.Args[3]
}
msg := &contract.MessageRegisterProfile{Address: addrBytes, Handle: handle, Bio: bio}
hash, err = signAndSend("register_profile", "type.googleapis.com/types.MessageRegisterProfile", msg, signerKey, height)
case "back":
if len(os.Args) < 4 {
fmt.Println("usage: halocli back <toAddressHex> <amount>")
os.Exit(1)
}
recipient = os.Args[2]
toAddr, e := hex.DecodeString(recipient)
if e != nil {
fmt.Printf("bad toAddress: %v\n", e)
os.Exit(1)
}
amount, e := strconv.ParseUint(os.Args[3], 10, 64)
if e != nil {
fmt.Printf("bad amount: %v\n", e)
os.Exit(1)
}
msg := &contract.MessageBack{FromAddress: addrBytes, ToAddress: toAddr, Amount: amount}
hash, err = signAndSend("back", "type.googleapis.com/types.MessageBack", msg, signerKey, height)
case "unback":
if len(os.Args) < 3 {
fmt.Println("usage: halocli unback <backingId>")
os.Exit(1)
}
backingId, e := strconv.ParseUint(os.Args[2], 10, 64)
if e != nil {
fmt.Printf("bad backingId: %v\n", e)
os.Exit(1)
}
msg := &contract.MessageUnback{FromAddress: addrBytes, BackingId: backingId}
hash, err = signAndSend("unback", "type.googleapis.com/types.MessageUnback", msg, signerKey, height)
default:
fmt.Printf("unknown command: %s\n", cmd)
os.Exit(1)
}

if err != nil {
fmt.Printf("transaction failed: %v\n", err)
os.Exit(1)
}

fmt.Printf("OK tx submitted, hash: %s\n", hash)
fmt.Println("waiting ~12s for inclusion in a block...")
time.Sleep(12 * time.Second)

switch cmd {
case "register":
out, e := getRawJSON(pluginRPC + "/v1/query/profiles")
if e != nil {
fmt.Printf("verify failed: %v\n", e)
} else {
fmt.Printf("profiles:\n%s\n", string(out))
}
case "back", "unback":
out, e := getRawJSON(pluginRPC + "/v1/query/backings")
if e != nil {
fmt.Printf("verify failed: %v\n", e)
} else {
fmt.Printf("backings:\n%s\n", string(out))
}
case "send":
bal, e := getAccountBalance(queryRPC, recipient)
if e != nil {
fmt.Printf("verify failed: %v\n", e)
} else {
fmt.Printf("recipient %s balance: %d\n", recipient, bal)
}
}
}
