// Waits until the website and the API answer, so tests don't start too early.
const targets = [`${process.env.BASE_URL}/`, `${process.env.API_URL}/readyz`]
const deadline = Date.now() + 120_000
for (const url of targets) {
  for (;;) {
    try {
      if ((await fetch(url)).ok) break
    } catch {
      // not up yet
    }
    if (Date.now() > deadline) throw new Error(`${url} did not come up in 2 minutes`)
    await new Promise((r) => setTimeout(r, 1000))
  }
}
console.log('website and API are up')
