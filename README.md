# Halo — Social-Fi on Canopy

> A conviction-based social network running as a sovereign appchain on Canopy.

Halo is a Social-Fi appchain built for **Canopy Vibe Code Contest #2** (theme: Social-Fi). Users create on-chain profiles and **back** the people they believe in by staking tokens. Each profile has a **conviction score** — the total stake backing it — and profiles are ranked on a live leaderboard. Backers can **unback** at any time to withdraw their stake.

Everything runs on a local Canopy chain through a custom Go plugin that defines three custom transaction types.

## Why it's Social-Fi

Attention on social platforms is cheap. Halo makes social signal **costly and honest**: to boost someone you lock real tokens behind them. Conviction is on-chain, transparent, and reversible — reputation backed by capital, not bots.

## Custom transactions

Halo defines three custom message types, validated and executed in contract/halo.go:

| Transaction | Message | Effect |
|---|---|---|
| register_profile | MessageRegisterProfile{Address, Handle, Bio} | Creates an on-chain profile |
| back | MessageBack{FromAddress, ToAddress, Amount} | Locks Amount from backer, raises target conviction |
| unback | MessageUnback{FromAddress, BackingId} | Releases the stake, lowers target conviction |

Each handler performs a single batched state read, computes in memory, then commits with one atomic state write (unback also deletes the backing entry).

On-chain state:

    Profile{Address, Handle, Bio, CreatedHeight, TotalBacking}
    Backing{Id, Backer, Target, Amount, StartHeight}
    BackingCounter{Count}

## Architecture

    Browser UI (api/public/index.html)
          |  HTTP :3001
      Express API (api/server.js)
        |                    |
    halocli-bin         Plugin RPC :50010  (read profiles / backings)
    (sign & submit)     Node RPC   :50002  (read balances)
        |
      Canopy node  <-->  Go plugin (custom tx logic)

- **Canopy chain** — sovereign appchain from a Canopy template; the node spawns the Go plugin.
- **Go plugin** (contract/) — implements register_profile / back / unback plus a read-only RPC server on :50010.
- **halocli** (halocli/) — CLI that builds, signs and submits the custom transactions.
- **API bridge** (api/server.js) — Express server that signs writes via halocli and proxies reads.
- **Web UI** (api/public/index.html) — conviction leaderboard with one-click Back / Unback.

## Running locally

Prerequisites: Go, Node.js, and a local Canopy chain configured with "plugin": "go".

1. Build the plugin and CLI:

       cd plugin/go
       make build
       go build -o halocli-bin ./halocli

2. Start the Canopy node (it spawns the plugin automatically):

       cd ~/canopy-contest/canopy
       canopy start

3. Start the API + UI:

       cd plugin/go/api
       npm install
       DEMO_ADDR=<address> DEMO_PRIV=<private-key> node server.js

4. Open http://localhost:3001 in a browser.

## Demo flow

1. Two profiles exist: @alice and @founder, both at conviction 0.
2. Click Back + on @founder — submits a back transaction.
3. After one block, @founder conviction rises and tops the leaderboard; the backer balance drops by stake + fee.
4. Click Unback x — submits an unback transaction; the stake is refunded and conviction returns to 0.

## Custom RPC

Read-only endpoints exposed by the plugin on :50010:

- GET /v1/query/profiles — all profiles (or ?address=)
- GET /v1/query/backings — all backings (or ?id=)

## Project structure

    plugin/go/
      contract/
        halo.go     custom tx logic (register_profile, back, unback)
        rpc.go      read-only query server (:50010)
      halocli/      CLI to sign and submit custom transactions
      api/
        server.js   Express API bridge (:3001)
        public/
          index.html  web UI

## License

MIT
