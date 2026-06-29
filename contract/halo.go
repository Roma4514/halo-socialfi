package contract

import (
"bytes"
"math/rand"
)

/* Halo: Social-Fi custom logic (profiles + backing) layered on the base contract */

// ---- state key prefixes owned by Halo (must be outside core-reserved 1-15) ----
var (
profilePrefix        = []byte{100} // store key prefix for Halo profiles
backingPrefix        = []byte{101} // store key prefix for Halo backings
backingCounterPrefix = []byte{102} // store key prefix for the global backing id counter
)

// KeyForProfile() returns the state key for a single profile record
func KeyForProfile(addr []byte) []byte { return JoinLenPrefix(profilePrefix, addr) }

// ProfilePrefix() returns the range prefix used to iterate over all profiles
func ProfilePrefix() []byte { return JoinLenPrefix(profilePrefix) }

// KeyForBacking() returns the state key for a single backing record
func KeyForBacking(id uint64) []byte { return JoinLenPrefix(backingPrefix, formatUint64(id)) }

// BackingPrefix() returns the range prefix used to iterate over all backings
func BackingPrefix() []byte { return JoinLenPrefix(backingPrefix) }

// KeyForBackingCounter() returns the state key for the global backing id counter
func KeyForBackingCounter() []byte { return JoinLenPrefix(backingCounterPrefix, []byte("c")) }

// ---- Halo-specific errors (codes 15+, base SDK uses 1-14) ----
func ErrEmptyHandle() *PluginError      { return NewError(15, DefaultModule, "handle cannot be empty") }
func ErrProfileExists() *PluginError    { return NewError(16, DefaultModule, "profile already exists") }
func ErrProfileNotFound() *PluginError  { return NewError(17, DefaultModule, "profile not found") }
func ErrBackingNotFound() *PluginError  { return NewError(18, DefaultModule, "backing not found") }
func ErrNotBacker() *PluginError        { return NewError(19, DefaultModule, "signer is not the backer") }
func ErrSelfBacking() *PluginError      { return NewError(20, DefaultModule, "cannot back your own profile") }

// =====================================================================================
// register_profile
// =====================================================================================

// CheckRegisterProfile() statelessly validates a 'register_profile' message
func (c *Contract) CheckRegisterProfile(msg *MessageRegisterProfile) *PluginCheckResponse {
if len(msg.Address) != 20 {
return &PluginCheckResponse{Error: ErrInvalidAddress()}
}
if len(msg.Handle) == 0 {
return &PluginCheckResponse{Error: ErrEmptyHandle()}
}
return &PluginCheckResponse{AuthorizedSigners: [][]byte{msg.Address}}
}

// DeliverRegisterProfile() creates a profile and charges the fee to the signer
func (c *Contract) DeliverRegisterProfile(msg *MessageRegisterProfile, fee, createdHeight uint64) *PluginDeliverResponse {
var (
accountKey               = KeyForAccount(msg.Address)
feePoolKey               = KeyForFeePool(c.Config.ChainId)
profileKey               = KeyForProfile(msg.Address)
accountQ, feeQ, profileQ = rand.Uint64(), rand.Uint64(), rand.Uint64()
account                  = new(Account)
feePool                  = new(Pool)
)
response, err := c.plugin.StateRead(c, &PluginStateReadRequest{
Keys: []*PluginKeyRead{
{QueryId: accountQ, Key: accountKey},
{QueryId: feeQ, Key: feePoolKey},
{QueryId: profileQ, Key: profileKey},
},
})
if err != nil {
return &PluginDeliverResponse{Error: err}
}
if response.Error != nil {
return &PluginDeliverResponse{Error: response.Error}
}
var accountBytes, feePoolBytes, profileBytes []byte
for _, resp := range response.Results {
if len(resp.Entries) == 0 {
continue
}
switch resp.QueryId {
case accountQ:
accountBytes = resp.Entries[0].Value
case feeQ:
feePoolBytes = resp.Entries[0].Value
case profileQ:
profileBytes = resp.Entries[0].Value
}
}
if len(profileBytes) > 0 {
return &PluginDeliverResponse{Error: ErrProfileExists()}
}
if err = Unmarshal(accountBytes, account); err != nil {
return &PluginDeliverResponse{Error: err}
}
if err = Unmarshal(feePoolBytes, feePool); err != nil {
return &PluginDeliverResponse{Error: err}
}
if account.Amount < fee {
return &PluginDeliverResponse{Error: ErrInsufficientFunds()}
}
account.Amount -= fee
feePool.Amount += fee
profile := &Profile{
Address:       msg.Address,
Handle:        msg.Handle,
Bio:           msg.Bio,
CreatedHeight: createdHeight,
TotalBacking:  0,
}
accountBytes, err = Marshal(account)
if err != nil {
return &PluginDeliverResponse{Error: err}
}
feePoolBytes, err = Marshal(feePool)
if err != nil {
return &PluginDeliverResponse{Error: err}
}
profileBytes, err = Marshal(profile)
if err != nil {
return &PluginDeliverResponse{Error: err}
}
resp, err := c.plugin.StateWrite(c, &PluginStateWriteRequest{
Sets: []*PluginSetOp{
{Key: accountKey, Value: accountBytes},
{Key: feePoolKey, Value: feePoolBytes},
{Key: profileKey, Value: profileBytes},
},
})
if err == nil {
err = resp.Error
}
return &PluginDeliverResponse{Error: err}
}

// =====================================================================================
// back
// =====================================================================================

// CheckBack() statelessly validates a 'back' message
func (c *Contract) CheckBack(msg *MessageBack) *PluginCheckResponse {
if len(msg.FromAddress) != 20 || len(msg.ToAddress) != 20 {
return &PluginCheckResponse{Error: ErrInvalidAddress()}
}
if msg.Amount == 0 {
return &PluginCheckResponse{Error: ErrInvalidAmount()}
}
if bytes.Equal(msg.FromAddress, msg.ToAddress) {
return &PluginCheckResponse{Error: ErrSelfBacking()}
}
return &PluginCheckResponse{Recipient: msg.ToAddress, AuthorizedSigners: [][]byte{msg.FromAddress}}
}

// DeliverBack() locks tokens from the backer and records a backing of the target profile
func (c *Contract) DeliverBack(msg *MessageBack, fee, createdHeight uint64) *PluginDeliverResponse {
var (
backerKey                         = KeyForAccount(msg.FromAddress)
feePoolKey                        = KeyForFeePool(c.Config.ChainId)
profileKey                        = KeyForProfile(msg.ToAddress)
counterKey                        = KeyForBackingCounter()
backerQ, feeQ, profileQ, counterQ = rand.Uint64(), rand.Uint64(), rand.Uint64(), rand.Uint64()
backer                            = new(Account)
feePool                           = new(Pool)
profile                           = new(Profile)
counter                           = new(BackingCounter)
)
response, err := c.plugin.StateRead(c, &PluginStateReadRequest{
Keys: []*PluginKeyRead{
{QueryId: backerQ, Key: backerKey},
{QueryId: feeQ, Key: feePoolKey},
{QueryId: profileQ, Key: profileKey},
{QueryId: counterQ, Key: counterKey},
},
})
if err != nil {
return &PluginDeliverResponse{Error: err}
}
if response.Error != nil {
return &PluginDeliverResponse{Error: response.Error}
}
var backerBytes, feePoolBytes, profileBytes, counterBytes []byte
for _, resp := range response.Results {
if len(resp.Entries) == 0 {
continue
}
switch resp.QueryId {
case backerQ:
backerBytes = resp.Entries[0].Value
case feeQ:
feePoolBytes = resp.Entries[0].Value
case profileQ:
profileBytes = resp.Entries[0].Value
case counterQ:
counterBytes = resp.Entries[0].Value
}
}
if len(profileBytes) == 0 {
return &PluginDeliverResponse{Error: ErrProfileNotFound()}
}
if err = Unmarshal(backerBytes, backer); err != nil {
return &PluginDeliverResponse{Error: err}
}
if err = Unmarshal(feePoolBytes, feePool); err != nil {
return &PluginDeliverResponse{Error: err}
}
if err = Unmarshal(profileBytes, profile); err != nil {
return &PluginDeliverResponse{Error: err}
}
if err = Unmarshal(counterBytes, counter); err != nil {
return &PluginDeliverResponse{Error: err}
}
amountToLock := msg.Amount + fee
if backer.Amount < amountToLock {
return &PluginDeliverResponse{Error: ErrInsufficientFunds()}
}
backingId := counter.Count
counter.Count = backingId + 1
backer.Amount -= amountToLock
feePool.Amount += fee
profile.TotalBacking += msg.Amount
backing := &Backing{
Id:          backingId,
Backer:      msg.FromAddress,
Target:      msg.ToAddress,
Amount:      msg.Amount,
StartHeight: createdHeight,
}
backerBytes, err = Marshal(backer)
if err != nil {
return &PluginDeliverResponse{Error: err}
}
feePoolBytes, err = Marshal(feePool)
if err != nil {
return &PluginDeliverResponse{Error: err}
}
profileBytes, err = Marshal(profile)
if err != nil {
return &PluginDeliverResponse{Error: err}
}
counterBytes, err = Marshal(counter)
if err != nil {
return &PluginDeliverResponse{Error: err}
}
backingBytes, err := Marshal(backing)
if err != nil {
return &PluginDeliverResponse{Error: err}
}
resp, err := c.plugin.StateWrite(c, &PluginStateWriteRequest{
Sets: []*PluginSetOp{
{Key: backerKey, Value: backerBytes},
{Key: feePoolKey, Value: feePoolBytes},
{Key: profileKey, Value: profileBytes},
{Key: counterKey, Value: counterBytes},
{Key: KeyForBacking(backingId), Value: backingBytes},
},
})
if err == nil {
err = resp.Error
}
return &PluginDeliverResponse{Error: err}
}

// =====================================================================================
// unback
// =====================================================================================

// CheckUnback() statelessly validates an 'unback' message
func (c *Contract) CheckUnback(msg *MessageUnback) *PluginCheckResponse {
if len(msg.FromAddress) != 20 {
return &PluginCheckResponse{Error: ErrInvalidAddress()}
}
return &PluginCheckResponse{AuthorizedSigners: [][]byte{msg.FromAddress}}
}

// DeliverUnback() returns locked tokens to the backer and removes the backing record
func (c *Contract) DeliverUnback(msg *MessageUnback, fee uint64) *PluginDeliverResponse {
var (
backerKey               = KeyForAccount(msg.FromAddress)
feePoolKey              = KeyForFeePool(c.Config.ChainId)
backingKey              = KeyForBacking(msg.BackingId)
backerQ, feeQ, backingQ = rand.Uint64(), rand.Uint64(), rand.Uint64()
backer                  = new(Account)
feePool                 = new(Pool)
backing                 = new(Backing)
)
response, err := c.plugin.StateRead(c, &PluginStateReadRequest{
Keys: []*PluginKeyRead{
{QueryId: backerQ, Key: backerKey},
{QueryId: feeQ, Key: feePoolKey},
{QueryId: backingQ, Key: backingKey},
},
})
if err != nil {
return &PluginDeliverResponse{Error: err}
}
if response.Error != nil {
return &PluginDeliverResponse{Error: response.Error}
}
var backerBytes, feePoolBytes, backingBytes []byte
for _, resp := range response.Results {
if len(resp.Entries) == 0 {
continue
}
switch resp.QueryId {
case backerQ:
backerBytes = resp.Entries[0].Value
case feeQ:
feePoolBytes = resp.Entries[0].Value
case backingQ:
backingBytes = resp.Entries[0].Value
}
}
if len(backingBytes) == 0 {
return &PluginDeliverResponse{Error: ErrBackingNotFound()}
}
if err = Unmarshal(backingBytes, backing); err != nil {
return &PluginDeliverResponse{Error: err}
}
if !bytes.Equal(backing.Backer, msg.FromAddress) {
return &PluginDeliverResponse{Error: ErrNotBacker()}
}
if err = Unmarshal(backerBytes, backer); err != nil {
return &PluginDeliverResponse{Error: err}
}
if err = Unmarshal(feePoolBytes, feePool); err != nil {
return &PluginDeliverResponse{Error: err}
}
if backer.Amount < fee {
return &PluginDeliverResponse{Error: ErrInsufficientFunds()}
}
profileKey := KeyForProfile(backing.Target)
profileQ := rand.Uint64()
profResp, err := c.plugin.StateRead(c, &PluginStateReadRequest{
Keys: []*PluginKeyRead{{QueryId: profileQ, Key: profileKey}},
})
if err != nil {
return &PluginDeliverResponse{Error: err}
}
if profResp.Error != nil {
return &PluginDeliverResponse{Error: profResp.Error}
}
var profileBytes []byte
for _, resp := range profResp.Results {
if resp.QueryId == profileQ && len(resp.Entries) > 0 {
profileBytes = resp.Entries[0].Value
}
}
profile := new(Profile)
if len(profileBytes) > 0 {
if err = Unmarshal(profileBytes, profile); err != nil {
return &PluginDeliverResponse{Error: err}
}
}
backer.Amount += backing.Amount
backer.Amount -= fee
feePool.Amount += fee
if profile.TotalBacking >= backing.Amount {
profile.TotalBacking -= backing.Amount
} else {
profile.TotalBacking = 0
}
backerBytes, err = Marshal(backer)
if err != nil {
return &PluginDeliverResponse{Error: err}
}
feePoolBytes, err = Marshal(feePool)
if err != nil {
return &PluginDeliverResponse{Error: err}
}
sets := []*PluginSetOp{
{Key: backerKey, Value: backerBytes},
{Key: feePoolKey, Value: feePoolBytes},
}
if len(profileBytes) > 0 {
pBytes, perr := Marshal(profile)
if perr != nil {
return &PluginDeliverResponse{Error: perr}
}
sets = append(sets, &PluginSetOp{Key: profileKey, Value: pBytes})
}
resp, err := c.plugin.StateWrite(c, &PluginStateWriteRequest{
Sets:    sets,
Deletes: []*PluginDeleteOp{{Key: backingKey}},
})
if err == nil {
err = resp.Error
}
return &PluginDeliverResponse{Error: err}
}
