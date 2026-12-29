import { request } from './client';
import { readVoterToken, saveVoterToken } from './storage';

export const listPolls = (page, options) => request(`/polls?page=${page}`, options);
export const getPoll = (id, options) => request(`/polls/${id}`, options);
export const createPoll = (body) => request('/polls', { method: 'POST', body });
export const updatePoll = (id, body) => request(`/polls/${id}`, { method: 'PUT', body });
export const deletePoll = (id) => request(`/polls/${id}`, { method: 'DELETE' });
export const closePoll = (id) => request(`/polls/${id}/close`, { method: 'POST' });
export const reopenPoll = (id) => request(`/polls/${id}/reopen`, { method: 'POST' });

function voterHeaders() {
  const token = readVoterToken();
  return token ? { 'X-Voter-Token': token } : {};
}

async function requestVoterToken() {
  const { voterToken } = await request('/public/voters', { method: 'POST' });
  saveVoterToken(voterToken);
}

export const getBallot = (slug, options) =>
  request(`/public/polls/${encodeURIComponent(slug)}`, { ...options, headers: voterHeaders() });

/** Votes as this browser, asking the server for a voter identity if needed. */
export async function castVote(slug, optionIds) {
  const send = () =>
    request(`/public/polls/${encodeURIComponent(slug)}/votes`, {
      method: 'POST',
      body: { optionIds },
      headers: voterHeaders(),
    });

  if (!readVoterToken()) await requestVoterToken();
  try {
    return await send();
  } catch (error) {
    if (error.code !== 'VOTER_REQUIRED') throw error;
    // The saved identity is no longer valid. Get a new one and retry once.
    await requestVoterToken();
    return send();
  }
}
