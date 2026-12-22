// @vitest-environment jsdom
import { act, cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { useIdleRedirect } from './useIdleRedirect';

function renderIdle(onIdle: () => void, isBlocked = () => false, timeout = 15_000) {
  function Page() {
    useIdleRedirect('/login', [], { onIdle, timeout, isBlocked });
    return <span>{useLocation().pathname}</span>;
  }
  vi.useFakeTimers();
  render(<MemoryRouter initialEntries={['/week']}><Page /></MemoryRouter>);
}

const advance = async (ms: number) => { await act(() => vi.advanceTimersByTimeAsync(ms)); };

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe('household inactivity timer', () => {
  it('resets on input and signs out to the profile picker', async () => {
    const signOut = vi.fn();
    renderIdle(signOut);
    await advance(14_000);
    window.dispatchEvent(new Event('input'));
    await advance(14_000);
    expect(signOut).not.toHaveBeenCalled();
    await advance(1_000);
    expect(signOut).toHaveBeenCalledOnce();
    expect(screen.getByText('/login')).toBeTruthy();
  });

  it('waits while an edit or upload blocks logout', async () => {
    const signOut = vi.fn();
    let blocked = true;
    renderIdle(signOut, () => blocked);
    await advance(30_000);
    expect(signOut).not.toHaveBeenCalled();
    blocked = false;
    await advance(15_000);
    expect(signOut).toHaveBeenCalledOnce();
  });

  it('can be turned off', async () => {
    const signOut = vi.fn();
    renderIdle(signOut, undefined, 0);
    await advance(300_000);
    expect(signOut).not.toHaveBeenCalled();
  });
});
