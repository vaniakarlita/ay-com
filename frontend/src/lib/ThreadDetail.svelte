<script lang="ts">
  import { onMount } from 'svelte';
  import { notesApi, threadApi, type CommunityNoteItem, type ThreadItem } from './api';
  import CreateThread from './components/CreateThread.svelte';
  import ThreadCard from './components/ThreadCard.svelte';
  import ThreadSkeleton from './components/ThreadSkeleton.svelte';
  import { navigate } from './router';

  let { threadId }: { threadId: string } = $props();

  let mainThread = $state<ThreadItem | null>(null);
  let parentThread = $state<ThreadItem | null>(null);
  let replies = $state<ThreadItem[]>([]);
  let loading = $state(true);
  let errorMsg = $state('');

  let noteSummary = $state('');
  let noteAiGenerated = $state(false);
  let notesList = $state<CommunityNoteItem[]>([]);
  let showOriginalNotes = $state(false);
  let showAddNote = $state(false);
  let newNoteContent = $state('');
  let savingNote = $state(false);

  async function loadNotes() {
    if (!threadId) return;
    try {
      const res = await notesApi.get(threadId);
      noteSummary = res.summary || '';
      noteAiGenerated = res.aiGenerated;
      notesList = res.notes || [];
    } catch {
      noteSummary = '';
      notesList = [];
    }
  }

  async function handleAddNote(e: Event) {
    e.preventDefault();
    if (!newNoteContent.trim() || savingNote) return;
    savingNote = true;
    try {
      await notesApi.add(threadId, newNoteContent.trim());
      newNoteContent = '';
      showAddNote = false;
      await loadNotes();
      showOriginalNotes = true;
    } catch (err: any) {
      alert(err.message || 'Failed to add community note');
    } finally {
      savingNote = false;
    }
  }

  async function handleRateNote(noteId: string, isHelpful: boolean) {
    try {
      await notesApi.rate(noteId, isHelpful);
      await loadNotes();
    } catch (err: any) {
      alert(err.message || 'Failed to rate note');
    }
  }

  async function loadData() {
    if (!threadId) return;
    loading = true;
    errorMsg = '';
    try {
      const t = await threadApi.getById(threadId);
      mainThread = t;

      if (t.parentId) {
        try {
          parentThread = await threadApi.getById(t.parentId);
        } catch {
          parentThread = null;
        }
      } else {
        parentThread = null;
      }

      const repRes = await threadApi.replies(threadId);
      replies = repRes.replies ?? [];
      await loadNotes();
    } catch (err: any) {
      errorMsg = err.message || 'Failed to load thread';
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    loadData();
  });

  $effect(() => {
    if (threadId) {
      loadData();
    }
  });

  function handleReplyCreated(newReply: ThreadItem) {
    replies = [...replies, newReply];
    if (mainThread) {
      mainThread.replyCount++;
    }
  }

  function handleThreadDeleted(id: string) {
    if (id === mainThread?.id) {
      navigate('/home');
    } else {
      replies = replies.filter((r) => r.id !== id);
      if (mainThread && mainThread.replyCount > 0) {
        mainThread.replyCount--;
      }
    }
  }
</script>

<div class="thread-detail-container">
  <header class="detail-header">
    <button type="button" class="btn-back" onclick={() => window.history.back()} aria-label="Go back">
      <svg viewBox="0 0 24 24" width="20" height="20">
        <path fill="currentColor" d="M20 11H7.83l5.59-5.59L12 4l-8 8 8 8 1.41-1.41L7.83 13H20v-2z" />
      </svg>
    </button>
    <h1>Thread</h1>
  </header>

  {#if loading}
    <div class="skeleton-wrap">
      <ThreadSkeleton />
      <ThreadSkeleton />
    </div>
  {:else if errorMsg}
    <div class="error-state">
      <p>{errorMsg}</p>
      <button class="btn-retry" onclick={loadData}>Retry</button>
    </div>
  {:else if mainThread}
    <div class="thread-flow">
      {#if parentThread}
        <div class="parent-thread-wrap">
          <ThreadCard thread={parentThread} onDelete={handleThreadDeleted} />
          <div class="connector-line"></div>
        </div>
      {/if}

      <div class="main-thread-card">
        <ThreadCard thread={mainThread} onDelete={handleThreadDeleted} />
      </div>

      <section class="community-notes-box">
        <div class="notes-header">
          <div class="notes-title">
            <strong>Community Notes</strong>
            {#if noteAiGenerated && noteSummary}
              <span class="ai-badge">AI-generated</span>
            {/if}
          </div>
          <div class="notes-actions">
            {#if notesList.length > 0}
              <button type="button" class="btn-note-link" onclick={() => { showOriginalNotes = !showOriginalNotes; }}>
                {showOriginalNotes ? 'Hide original notes' : `View original notes (${notesList.length})`}
              </button>
            {/if}
            <button type="button" class="btn-note-link" onclick={() => { showAddNote = !showAddNote; }}>
              {showAddNote ? 'Cancel' : '+ Add Note'}
            </button>
          </div>
        </div>

        {#if noteSummary}
          <p class="note-summary">{noteSummary}</p>
        {:else if notesList.length === 0}
          <p class="note-empty">No community notes yet. Readers can add helpful context.</p>
        {/if}

        {#if showAddNote}
          <form class="add-note-form" onsubmit={handleAddNote}>
            <textarea
              rows="2"
              maxlength="500"
              placeholder="Add context, corrections, or sources..."
              bind:value={newNoteContent}
            ></textarea>
            <div class="add-note-foot">
              <button type="submit" class="btn-note-submit" disabled={savingNote || !newNoteContent.trim()}>
                {savingNote ? 'Submitting...' : 'Submit Note'}
              </button>
            </div>
          </form>
        {/if}

        {#if showOriginalNotes && notesList.length > 0}
          <div class="original-notes-list">
            {#each notesList as n (n.id)}
              <div class="original-note-item">
                <p class="orig-text">{n.content}</p>
                <div class="orig-rate">
                  <button
                    type="button"
                    class:active={n.myRating === true}
                    onclick={() => handleRateNote(n.id, true)}
                  >
                    Helpful ({n.helpfulCount})
                  </button>
                  <button
                    type="button"
                    class:active={n.myRating === false}
                    onclick={() => handleRateNote(n.id, false)}
                  >
                    Not Helpful ({n.notHelpfulCount})
                  </button>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </section>

      <div class="reply-composer">
        <div class="replying-to">
          Replying to <span class="highlight">@{mainThread.authorUsername}</span>
        </div>
        <CreateThread
          parentId={mainThread.id}
          placeholder="Post your reply"
          onCreated={handleReplyCreated}
        />
      </div>

      <section class="replies-list">
        {#if replies.length === 0}
          <div class="empty-replies">
            <p>No replies yet. Be the first to reply!</p>
          </div>
        {:else}
          {#each replies as reply (reply.id)}
            <div class="reply-card-wrap">
              <ThreadCard thread={reply} onDelete={handleThreadDeleted} />
            </div>
          {/each}
        {/if}
      </section>
    </div>
  {/if}
</div>

<style lang="scss">
  .thread-detail-container {
    width: 100%;
    min-height: 100vh;
  }

  .detail-header {
    position: sticky;
    top: 0;
    z-index: 20;
    display: flex;
    align-items: center;
    gap: 1.5rem;
    padding: 0.75rem 1rem;
    background: var(--bg);
    backdrop-filter: blur(12px);
    border-bottom: 1px solid var(--border);

    h1 {
      font-size: 1.25rem;
      font-weight: 700;
      margin: 0;
    }
  }

  .btn-back {
    background: transparent;
    border: none;
    display: flex;
    align-items: center;
    justify-content: center;
    width: 36px;
    height: 36px;
    border-radius: 50%;
    cursor: pointer;
    color: var(--text);
    transition: background-color 0.15s ease;

    &:hover {
      background-color: var(--border);
    }
  }

  .skeleton-wrap {
    padding: 1rem;
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  .error-state {
    padding: 3rem 1rem;
    text-align: center;
    color: var(--text-muted);

    .btn-retry {
      margin-top: 1rem;
      padding: 0.5rem 1.25rem;
      border-radius: 9999px;
      border: 1px solid var(--border);
      background: var(--surface);
      color: var(--text);
      cursor: pointer;
      font-weight: 600;

      &:hover {
        background: var(--border);
      }
    }
  }

  .thread-flow {
    display: flex;
    flex-direction: column;
  }

  .parent-thread-wrap {
    position: relative;
  }

  .connector-line {
    position: absolute;
    left: 35px;
    bottom: -1px;
    top: 55px;
    width: 2px;
    background-color: var(--border);
    z-index: 1;
  }

  .main-thread-card {
    border-bottom: 1px solid var(--border);
  }

  .community-notes-box {
    padding: 0.85rem 1rem;
    border-bottom: 1px solid var(--border);
    background: rgba(29, 155, 240, 0.04);
    display: flex;
    flex-direction: column;
    gap: 0.55rem;
  }

  .notes-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 0.5rem;
    flex-wrap: wrap;
  }

  .notes-title {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    font-size: 0.9rem;
  }

  .ai-badge {
    font-size: 0.7rem;
    font-weight: 700;
    padding: 0.12rem 0.45rem;
    border-radius: 9999px;
    background: rgba(29, 155, 240, 0.18);
    color: var(--primary, #1d9bf0);
  }

  .notes-actions {
    display: flex;
    gap: 0.75rem;
  }

  .btn-note-link {
    background: none;
    border: none;
    color: var(--primary, #1d9bf0);
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
    padding: 0;
  }

  .note-summary {
    margin: 0;
    font-size: 0.9rem;
    line-height: 1.45;
  }

  .note-empty {
    margin: 0;
    font-size: 0.82rem;
    color: var(--text-muted);
  }

  .add-note-form {
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
    textarea {
      width: 100%;
      padding: 0.55rem 0.75rem;
      border-radius: 8px;
      border: 1px solid var(--border);
      background: transparent;
      color: var(--text);
      box-sizing: border-box;
    }
    .add-note-foot { display: flex; justify-content: flex-end; }
  }

  .btn-note-submit {
    padding: 0.4rem 0.9rem;
    border-radius: 9999px;
    border: none;
    background: var(--primary, #1d9bf0);
    color: #fff;
    font-weight: 700;
    font-size: 0.8rem;
    cursor: pointer;
  }

  .original-notes-list {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    margin-top: 0.25rem;
  }

  .original-note-item {
    padding: 0.6rem 0.75rem;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--surface, transparent);
    .orig-text { margin: 0 0 0.4rem; font-size: 0.85rem; }
    .orig-rate {
      display: flex;
      gap: 0.5rem;
      button {
        padding: 0.2rem 0.55rem;
        border-radius: 9999px;
        border: 1px solid var(--border);
        background: transparent;
        color: var(--text);
        font-size: 0.75rem;
        cursor: pointer;
        &.active { border-color: var(--primary, #1d9bf0); color: var(--primary, #1d9bf0); font-weight: 700; }
      }
    }
  }

  .reply-composer {
    padding: 0.75rem 1rem;
    border-bottom: 1px solid var(--border);
    background: var(--bg);

    .replying-to {
      font-size: 0.85rem;
      color: var(--text-muted);
      margin-bottom: 0.5rem;
      margin-left: 3rem;

      .highlight {
        color: var(--accent);
      }
    }
  }

  .replies-list {
    display: flex;
    flex-direction: column;
  }

  .reply-card-wrap {
    border-bottom: 1px solid var(--border);
  }

  .empty-replies {
    padding: 3rem 1rem;
    text-align: center;
    color: var(--text-muted);
    font-size: 0.95rem;
  }
</style>
