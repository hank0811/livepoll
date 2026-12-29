import { act, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { AuthProvider } from '../context/AuthContext';
import VotePage from '../pages/VotePage';

class FakeSocket {
  static CLOSED = 3;
  constructor(url) {
    this.url = url;
    FakeSocket.last = this;
  }
  close() {
    this.readyState = FakeSocket.CLOSED;
  }
  send(event) {
    act(() => this.onmessage({ data: JSON.stringify(event) }));
  }
}

const poll = {
  id: '1',
  slug: 'abc',
  question: 'Tabs or spaces?',
  description: '',
  options: [
    { id: 'a', text: 'Tabs' },
    { id: 'b', text: 'Spaces' },
  ],
  allowMultiple: false,
  requireLogin: false,
  status: 'open',
  closesAt: null,
};
const results = (a, b) => ({ pollId: '1', totalVotes: a + b, counts: { a, b } });
const reply = (status, body) => ({ ok: status < 400, status, json: async () => body });
const failure = (status, code) => reply(status, { error: { code, message: code } });

function open(respond) {
  vi.stubGlobal('WebSocket', FakeSocket);
  vi.stubGlobal('fetch', vi.fn(async (url, options) => respond(url, options)));
  render(
    <MemoryRouter initialEntries={['/p/abc']}>
      <AuthProvider>
        <Routes>
          <Route path="/p/:slug" element={<VotePage />} />
        </Routes>
      </AuthProvider>
    </MemoryRouter>,
  );
}

afterEach(() => vi.unstubAllGlobals());

test('votes with a server-issued identity, then follows live results', async () => {
  let sentToken;
  open((url, options) => {
    if (url.endsWith('/voters')) return reply(201, { voterToken: 'signed' });
    if (url.endsWith('/votes')) {
      sentToken = options.headers['X-Voter-Token'];
      expect(JSON.parse(options.body)).toEqual({ optionIds: ['b'] });
      return reply(201, { poll, results: results(0, 1), myVote: ['b'] });
    }
    return reply(200, { poll, results: results(0, 0), myVote: null });
  });

  await userEvent.click(await screen.findByLabelText('Spaces'));
  await userEvent.click(screen.getByRole('button', { name: 'Vote' }));
  expect(await screen.findByText('1 vote')).toBeInTheDocument();
  expect(screen.getByText('Your vote')).toBeInTheDocument();
  expect(sentToken).toBe('signed');

  FakeSocket.last.send({ type: 'results', results: results(3, 1) });
  expect(screen.getByText('4 votes')).toBeInTheDocument();
});

test('asks for a choice before sending anything', async () => {
  open(() => reply(200, { poll, results: results(0, 0), myVote: null }));
  await userEvent.click(await screen.findByRole('button', { name: 'Vote' }));
  expect(screen.getByRole('alert')).toHaveTextContent('Choose an option first.');
  expect(fetch).toHaveBeenCalledTimes(1);
});

test('switches to results when the owner closes the poll', async () => {
  open(() => reply(200, { poll, results: results(2, 1), myVote: null }));
  await screen.findByRole('button', { name: 'Vote' });
  await act(() => new Promise((resolve) => setTimeout(resolve, 5)));
  FakeSocket.last.send({ type: 'poll', poll: { ...poll, status: 'closed' } });
  expect(screen.getByText('Voting has ended.')).toBeInTheDocument();
  expect(screen.queryByRole('button', { name: 'Vote' })).not.toBeInTheDocument();
});

test('explains an unknown link', async () => {
  open(() => failure(404, 'NOT_FOUND'));
  expect(await screen.findByText('Poll not found')).toBeInTheDocument();
});
