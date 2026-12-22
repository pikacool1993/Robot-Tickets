import { createServer } from 'node:http'
import {
  readFileSync,
  mkdirSync,
  writeFileSync,
  renameSync,
  existsSync,
} from 'node:fs'
import { fileURLToPath } from 'node:url'
import { resolve, extname } from 'node:path'
import { splitSamples } from '../../packages/quotation-engine/index.ts'
const here = fileURLToPath(new URL('.', import.meta.url))
const dir = process.env.LAB_TEST_DIR || resolve(here, '../../data/quotation')
mkdirSync(dir, { recursive: true })
const db = resolve(dir, 'lab.json')
const source = resolve(here, '../performance-registration/演出报价格式例子.txt')
let state = existsSync(db)
  ? JSON.parse(readFileSync(db, 'utf8'))
  : { revision: 0, samples: [], rules: [], reports: [] }
const port = process.env.LAB_TEST_DIR ? 4387 : 4386
const url = 'http://127.0.0.1:' + port
createServer(async (req, res) => {
  res.setHeader('Cache-Control', 'no-store')
  const fail = (code) => {
    res.writeHead(code)
    res.end()
  }
  if (req.headers.host !== url.slice(7)) return fail(403)
  try {
    if (req.url === '/api/lab') {
      if (req.method === 'POST') {
        if (
          req.headers.origin !== url ||
          req.headers['content-type'] !== 'application/json'
        )
          return fail(403)
        let body = ''
        req.setEncoding('utf8')
        for await (const chunk of req) {
          body += chunk
          if (body.length > 16000000) return fail(413)
        }
        const next = JSON.parse(body)
        if (next.revision !== state.revision) return fail(409)
        if (
          !['samples', 'rules', 'reports'].every((k) => Array.isArray(next[k]))
        )
          return fail(400)
        next.revision++
        writeFileSync(db + '.tmp', JSON.stringify(next, null, 2))
        renameSync(db + '.tmp', db)
        state = next
      }
      res.setHeader('Content-Type', 'application/json')
      return res.end(
        JSON.stringify(
          req.method === 'POST'
            ? state.revision
            : {
                ...state,
                seed: existsSync(source)
                  ? splitSamples(readFileSync(source, 'utf8'))
                  : [],
              },
        ),
      )
    }
    const name = req.url === '/' ? 'index.html' : req.url.slice(1)
    if (!/^(index\.html|assets\/[\w.-]+\.(js|css))$/.test(name))
      return fail(404)
    res.setHeader(
      'Content-Type',
      { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css' }[
        extname(name)
      ] + ';charset=utf-8',
    )
    res.end(readFileSync(resolve(here, 'dist', name)))
  } catch (err) {
    fail(err.code === 'ENOENT' ? 404 : 500)
  }
}).listen(port, '127.0.0.1', () => console.log(url))
