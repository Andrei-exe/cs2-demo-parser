// Every call to the Go API lives here. Same origin: Vite's dev proxy
// (npm run dev) or nginx (Docker) forwards /api to the Go server.

export class ApiError extends Error {
  constructor(message, status) {
    super(message)
    this.status = status // 0 when the server couldn't be reached at all
  }
}

// 503 from the read routes means the API runs without DATABASE_URL
export const isNoDatabase = (err) => err instanceof ApiError && err.status === 503

const getJSON = async (url) => {
  let res
  try {
    res = await fetch(url)
  } catch {
    throw new ApiError('Could not reach the server. Is the API running?', 0)
  }
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new ApiError(data.error || `Request failed (HTTP ${res.status})`, res.status)
  return data
}

export const listMatches = (limit, offset) =>
  getJSON(`/api/matches?limit=${limit}&offset=${offset}`).then((d) => d.matches)

export const getMatch = (hash) => getJSON(`/api/matches/${encodeURIComponent(hash)}`)

// Steam IDs are passed around as strings: they don't fit in a JS number
export const getPlayer = (steamId) => getJSON(`/api/players/${encodeURIComponent(steamId)}`)

export const listPlayerMatches = (steamId, limit, offset) =>
  getJSON(`/api/players/${encodeURIComponent(steamId)}/matches?limit=${limit}&offset=${offset}`).then(
    (d) => d.matches
  )

// fetch() can't report upload progress, XMLHttpRequest can. Resolves with the job id.
export const uploadDemo = (file, onProgress) =>
  new Promise((resolve, reject) => {
    const formData = new FormData()
    formData.append('demo', file)

    const xhr = new XMLHttpRequest()
    xhr.open('POST', '/api/upload')
    xhr.responseType = 'json'

    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) onProgress(e.loaded / e.total)
    }
    xhr.onload = () => {
      const data = xhr.response || {}
      if (xhr.status === 202 && data.job_id) {
        resolve(data.job_id)
        return
      }
      let message = data.error || `Upload failed (HTTP ${xhr.status})`
      const retryAfter = xhr.getResponseHeader('Retry-After')
      if (xhr.status === 503 && retryAfter) message += ` (retry in ${retryAfter}s)`
      reject(new Error(message))
    }
    xhr.onerror = () => reject(new Error('Could not reach the server. Is the API running?'))
    xhr.send(formData)
  })

// Follows a job live through Server-Sent Events. Returns a function that stops following.
export const followJob = (jobId, { onProgress, onDone, onFailed }) => {
  let finished = false
  const source = new EventSource(`/api/jobs/${jobId}/events`)
  const close = () => source.close()

  source.addEventListener('progress', (e) => {
    const data = JSON.parse(e.data)
    onProgress(data.status, data.progress)
  })
  source.addEventListener('done', (e) => {
    finished = true
    // Close first: EventSource would otherwise reconnect when the server ends the stream
    close()
    onDone(JSON.parse(e.data))
  })
  source.addEventListener('failed', (e) => {
    finished = true
    close()
    onFailed(JSON.parse(e.data).error || 'Parsing failed')
  })
  source.onerror = () => {
    if (finished) return
    close()
    onFailed('Lost connection to the server while parsing')
  }

  return close
}

// The result of the last uploads, kept in memory so the match page can show it
// right away, even when the API runs without a database to load it from.
const uploaded = new Map()

export const rememberUpload = (hash, result, cached) => uploaded.set(hash, { result, cached })
export const recallUpload = (hash) => uploaded.get(hash)
