// Sends real votes from many separate voters, to watch the results move.
// Usage: node scripts/simulate-votes.mjs <poll slug> [votes=25] [delay ms=150]
// Set API_URL to test a deployed server.
const [slug, votes = '25', delay = '150'] = process.argv.slice(2);
const api = `${process.env.API_URL ?? 'http://localhost:8080'}/api/v1/public`;

if (!slug) {
  console.error('Usage: node scripts/simulate-votes.mjs <poll slug> [votes] [delay ms]');
  process.exit(1);
}

async function call(path, options) {
  const response = await fetch(api + path, options);
  const body = await response.json();
  if (!response.ok) throw new Error(`${response.status} ${body.error.message}`);
  return body;
}

const { poll } = await call(`/polls/${slug}`);
let results;
for (let i = 0; i < Number(votes); i += 1) {
  const { voterToken } = await call('/voters', { method: 'POST' });
  const option = poll.options[Math.floor(Math.random() * poll.options.length)];
  ({ results } = await call(`/polls/${slug}/votes`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Voter-Token': voterToken },
    body: JSON.stringify({ optionIds: [option.id] }),
  }));
  await new Promise((resolve) => setTimeout(resolve, Number(delay)));
}
console.log(`Total is now ${results.totalVotes}.`);
for (const option of poll.options) console.log(`  ${option.text}: ${results.counts[option.id]}`);
