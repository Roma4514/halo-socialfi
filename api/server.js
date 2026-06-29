const express = require('express')
const cors = require('cors')
const { execFile } = require('child_process')
const path = require('path')

const app = express()
app.use(cors())
app.use(express.json())
app.use(express.static(path.join(__dirname, 'public')))

const PLUGIN_DIR = path.resolve(__dirname, '..')
const HALOCLI = path.join(PLUGIN_DIR, 'halocli-bin')
const PLUGIN_RPC = 'http://localhost:50010'
const NODE_RPC = 'http://localhost:50002'
const DEMO_PRIV = process.env.DEMO_PRIV || ''
const DEMO_ADDR = process.env.DEMO_ADDR || ''

function runCli(args) {
  return new Promise((resolve) => {
    const env = Object.assign({}, process.env, { HALO_PRIVKEY: DEMO_PRIV })
    execFile(HALOCLI, args, { cwd: PLUGIN_DIR, env: env }, (err, stdout, stderr) => {
      const out = ((stdout || '') + (stderr || '')).trim()
      resolve({ ok: !err, output: out })
    })
  })
}

app.get('/api/me', (req, res) => {
  res.json({ address: DEMO_ADDR })
})

app.get('/api/balance', async (req, res) => {
  try {
    const r = await fetch(NODE_RPC + '/v1/query/account', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ address: DEMO_ADDR }),
    })
    res.json(await r.json())
  } catch (e) {
    res.status(500).json({ error: String(e) })
  }
})

app.get('/api/profiles', async (req, res) => {
  try {
    const r = await fetch(PLUGIN_RPC + '/v1/query/profiles')
    res.json(await r.json())
  } catch (e) {
    res.status(500).json({ error: String(e) })
  }
})

app.get('/api/backings', async (req, res) => {
  try {
    const r = await fetch(PLUGIN_RPC + '/v1/query/backings')
    res.json(await r.json())
  } catch (e) {
    res.status(500).json({ error: String(e) })
  }
})

app.post('/api/register', async (req, res) => {
  const handle = req.body.handle
  const bio = req.body.bio || ''
  res.json(await runCli(['register', handle, bio]))
})

app.post('/api/back', async (req, res) => {
  const to = req.body.to
  const amount = req.body.amount
  res.json(await runCli(['back', to, String(amount)]))
})

app.post('/api/unback', async (req, res) => {
  const backingId = req.body.backingId
  res.json(await runCli(['unback', String(backingId)]))
})

const PORT = 3001
app.listen(PORT, () => console.log('Halo API on http://localhost:' + PORT))
