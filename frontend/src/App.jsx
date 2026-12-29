import { useEffect } from 'react';
import { Route, Routes, useLocation } from 'react-router-dom';
import Layout from './components/Layout';
import { GuestOnly, RequireAuth } from './components/RouteGuards';
import CreatePollPage from './pages/CreatePollPage';
import DashboardPage from './pages/DashboardPage';
import EditPollPage from './pages/EditPollPage';
import LandingPage from './pages/LandingPage';
import LoginPage from './pages/LoginPage';
import ManagePollPage from './pages/ManagePollPage';
import NotFoundPage from './pages/NotFoundPage';
import ResultsPage from './pages/ResultsPage';
import SignupPage from './pages/SignupPage';
import VotePage from './pages/VotePage';

export default function App() {
  const { pathname } = useLocation();
  useEffect(() => {
    window.scrollTo(0, 0);
  }, [pathname]);

  return (
    <Routes>
      <Route element={<Layout />}>
        <Route index element={<LandingPage />} />
        <Route element={<GuestOnly />}>
          <Route path="login" element={<LoginPage />} />
          <Route path="signup" element={<SignupPage />} />
        </Route>
        <Route element={<RequireAuth />}>
          <Route path="dashboard" element={<DashboardPage />} />
          <Route path="polls/new" element={<CreatePollPage />} />
          <Route path="polls/:id" element={<ManagePollPage />} />
          <Route path="polls/:id/edit" element={<EditPollPage />} />
        </Route>
        <Route path="p/:slug" element={<VotePage />} />
        <Route path="p/:slug/results" element={<ResultsPage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
    </Routes>
  );
}
