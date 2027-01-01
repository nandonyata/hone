export async function api(path, body) {
  const response = await fetch(`/api/${path}`, body === undefined ? {} : {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  if (response.status === 204) return null
  const data = await response.json().catch(() => null)
  if (!response.ok || data === null) {
    const error = new Error(data?.error || 'Could not connect to Hone. Try again.')
    error.status = response.status
    throw error
  }
  return data
}

export function challengeKey(track, challenge) {
  return `${track}/${challenge}`
}
