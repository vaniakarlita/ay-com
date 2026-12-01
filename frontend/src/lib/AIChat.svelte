<script lang="ts">
  import { onMount } from 'svelte';
  import { aiApi, type AIChatMessage } from './api';
  import { navigate } from './router';

  let messages = $state<AIChatMessage[]>([]);
  let question = $state('');
  let loading = $state(true);
  let sending = $state(false);
  let errorMsg = $state('');
  let scrollEl: HTMLDivElement;

  onMount(async () => {
    try {
      const res = await aiApi.getHistory();
      messages = res.messages || [];
    } catch (err: any) {
      errorMsg = err.message || 'Failed to load chat history';
    } finally {
      loading = false;
      scrollToBottom();
    }
  });

  function scrollToBottom() {
    setTimeout(() => {
      if (scrollEl) scrollEl.scrollTop = scrollEl.scrollHeight;
    }, 30);
  }

  async function handleAsk(e: Event) {
    e.preventDefault();
    const q = question.trim();
    if (!q || sending) return;

    errorMsg = '';
    question = '';
    messages = [
      ...messages,
      { id: 'tmp-' + Date.now(), role: 'user', content: q },
    ];
    scrollToBottom();

    sending = true;
    try {
      const res = await aiApi.chat(q);
      messages = [
        ...messages,
        {
          id: 'ans-' + Date.now(),
          role: 'assistant',
          content: res.answer,
          sources: res.sources || [],
        },
      ];
      scrollToBottom();
    } catch (err: any) {
      errorMsg = err.message || 'Failed to get AI response';
    } finally {
      sending = false;
    }
  }

  async function handleClear() {
    if (!confirm('Clear your AI conversation history?')) return;
    try {
      await aiApi.clearHistory();
      messages = [];
    } catch (err: any) {
      errorMsg = err.message || 'Failed to clear history';
    }
  }
</script>

<div class="ai-chat-page">
  <header class="chat-header">
    <div>
      <h1>AY.com AI Assistant</h1>
      <p class="subtitle">Ask questions about threads, discussions, and communities you have access to.</p>
    </div>
    {#if messages.length > 0}
      <button type="button" class="btn btn-outline btn-sm" onclick={handleClear}>Clear History</button>
    {/if}
  </header>

  {#if errorMsg}
    <div class="alert-error" role="alert">{errorMsg}</div>
  {/if}

  <div class="messages-area" bind:this={scrollEl}>
    {#if loading}
      <div class="hint">Loading conversation...</div>
    {:else if messages.length === 0}
      <div class="empty-box">
        <h3>Ask anything about AY.com</h3>
        <p>Answers are grounded in accessible threads with clickable sources.</p>
      </div>
    {:else}
      {#each messages as m (m.id)}
        <div class="msg-row" class:user={m.role === 'user'}>
          <div class="bubble" class:user={m.role === 'user'}>
            <div class="text">{m.content}</div>
            {#if m.sources && m.sources.length > 0}
              <div class="sources">
                <div class="sources-label">Sources:</div>
                {#each m.sources as src, idx}
                  <button
                    type="button"
                    class="source-link"
                    onclick={() => navigate(src.url)}
                  >
                    [{idx + 1}] {src.snippet}...
                  </button>
                {/each}
              </div>
            {/if}
          </div>
        </div>
      {/each}
      {#if sending}
        <div class="msg-row">
          <div class="bubble typing">Thinking...</div>
        </div>
      {/if}
    {/if}
  </div>

  <form class="ask-form" onsubmit={handleAsk}>
    <input
      type="text"
      placeholder="Ask a question about AY.com..."
      bind:value={question}
      maxlength="500"
      disabled={sending}
    />
    <button type="submit" class="btn btn-primary" disabled={sending || !question.trim()}>
      {sending ? 'Asking...' : 'Ask'}
    </button>
  </form>
</div>

<style lang="scss">
  .ai-chat-page {
    display: flex;
    flex-direction: column;
    height: 100vh;
    max-width: 720px;
    margin: 0 auto;
    border-right: 1px solid var(--border);
  }

  .chat-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0.9rem 1rem;
    border-bottom: 1px solid var(--border);
    h1 { margin: 0; font-size: 1.2rem; font-weight: 800; }
    .subtitle { margin: 0.2rem 0 0; font-size: 0.82rem; color: var(--muted); }
  }

  .messages-area {
    flex: 1;
    overflow-y: auto;
    padding: 1rem;
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }

  .msg-row {
    display: flex;
    justify-content: flex-start;
    &.user { justify-content: flex-end; }
  }

  .bubble {
    max-width: 80%;
    padding: 0.75rem 1rem;
    border-radius: 14px;
    background: var(--surface-hover, rgba(128, 128, 128, 0.14));
    font-size: 0.92rem;
    line-height: 1.45;

    &.user {
      background: var(--primary, #1d9bf0);
      color: #fff;
    }

    &.typing {
      opacity: 0.7;
      font-style: italic;
    }
  }

  .text {
    white-space: pre-wrap;
    word-break: break-word;
  }

  .sources {
    margin-top: 0.65rem;
    padding-top: 0.5rem;
    border-top: 1px solid rgba(128, 128, 128, 0.25);
    display: flex;
    flex-direction: column;
    gap: 0.3rem;

    .sources-label { font-size: 0.75rem; font-weight: 700; color: var(--muted); }
    .source-link {
      text-align: left;
      background: rgba(29, 155, 240, 0.1);
      border: 1px solid rgba(29, 155, 240, 0.25);
      color: var(--primary, #1d9bf0);
      padding: 0.35rem 0.55rem;
      border-radius: 8px;
      font-size: 0.8rem;
      cursor: pointer;
    }
  }

  .ask-form {
    display: flex;
    gap: 0.5rem;
    padding: 0.85rem 1rem;
    border-top: 1px solid var(--border);

    input {
      flex: 1;
      padding: 0.6rem 0.9rem;
      border-radius: 9999px;
      border: 1px solid var(--border);
      background: transparent;
      color: var(--text);
      font-size: 0.92rem;
    }
  }

  .btn {
    padding: 0.55rem 1.15rem;
    border-radius: 9999px;
    border: none;
    font-weight: 700;
    cursor: pointer;
    font-size: 0.88rem;
  }
  .btn-sm { padding: 0.35rem 0.8rem; font-size: 0.78rem; }
  .btn-primary { background: var(--primary, #1d9bf0); color: #fff; }
  .btn-outline { background: transparent; border: 1px solid var(--border); color: var(--text); }
  .btn:disabled { opacity: 0.6; cursor: not-allowed; }
  .hint, .empty-box { text-align: center; padding: 2rem 1rem; color: var(--muted); }
  .alert-error { background: rgba(239, 68, 68, 0.14); color: #ef4444; padding: 0.65rem 1rem; font-size: 0.86rem; }
</style>
