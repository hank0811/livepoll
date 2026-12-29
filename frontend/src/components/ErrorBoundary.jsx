import { Component } from 'react';
import { Message } from './States';

export default class ErrorBoundary extends Component {
  state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  render() {
    if (!this.state.failed) return this.props.children;
    return (
      <Message title="This page stopped working" text="Reload to continue. Your polls and votes are safe.">
        <button className="btn btn-primary" onClick={() => window.location.reload()}>
          Reload page
        </button>
      </Message>
    );
  }
}
