<script lang="ts">
  import { onMount } from 'svelte';
  import { exploreApi, threadApi, uploadChatMedia, type CategoryItem, type SuggestedUser, type ThreadItem } from '../api';
  import { currentUser } from '../user';
  import WordCounter from './WordCounter.svelte';

  let {
    onCreated,
    placeholder = "What's happening?",
    autoFocus = false,
    parentId,
  }: {
    onCreated?: (thread: ThreadItem) => void;
    placeholder?: string;
    autoFocus?: boolean;
    parentId?: string;
  } = $props();

  let content = $state('');
  let replyPermission = $state('everyone');
  let viewPermission = $state('everyone');
  let selectedCategory = $state('');
  let isScheduling = $state(false);
  let scheduledDate = $state('');
  let scheduledTime = $state('');
  let isPosting = $state(false);
  let errorMsg = $state('');
  let categories = $state<CategoryItem[]>([]);
  let mediaItems = $state<{ url: string; mediaType: string }[]>([]);
  let uploadingMedia = $state(false);
  let mediaInput: HTMLInputElement | undefined = $state();
  let showPoll = $state(false);
  let pollOptions = $state<string[]>(['', '']);
  let pollDurationMinutes = $state(1440);
  let textareaEl: HTMLTextAreaElement | undefined = $state();
  let mentionSuggestions = $state<SuggestedUser[]>([]);
  let showMentions = $state(false);
  let mentionStartIdx = $state(-1);
  let mentionTimer: ReturnType<typeof setTimeout> | null = null;

  function handleContentInput() {
    if (!textareaEl) return;
    const pos = textareaEl.selectionStart ?? content.length;
    const before = content.slice(0, pos);
    const match = before.match(/(?:^|\s)@([a-zA-Z0-9_]*)$/);
    if (!match) {
      showMentions = false;
      mentionSuggestions = [];
      return;
    }
    const query = match[1];
    mentionStartIdx = pos - query.length - 1;
    if (mentionTimer) clearTimeout(mentionTimer);
    if (!query) {
      showMentions = false;
      mentionSuggestions = [];
      return;
    }
    mentionTimer = setTimeout(async () => {
      try {
        const res = await exploreApi.suggest(query);
        mentionSuggestions = res.users || [];
        showMentions = mentionSuggestions.length > 0;
      } catch {
        mentionSuggestions = [];
        showMentions = false;
      }
    }, 150);
  }

  function selectMention(user: SuggestedUser) {
    if (mentionStartIdx < 0) return;
    const pos = textareaEl?.selectionStart ?? content.length;
    const before = content.slice(0, mentionStartIdx);
    const after = content.slice(pos);
    const inserted = `@${user.username} `;
    content = `${before}${inserted}${after}`;
    showMentions = false;
    mentionSuggestions = [];
    const nextPos = before.length + inserted.length;
    setTimeout(() => {
      textareaEl?.focus();
      textareaEl?.setSelectionRange(nextPos, nextPos);
    }, 0);
  }

  // Calculate word count (splitting by whitespace)
  const wordCount = $derived.by(() => {
    const trimmed = content.trim();
    if (!trimmed) return 0;
    return trimmed.split(/\s+/).length;
  });

  const maxWords = 100; // Limit word count for circular indicator demonstration
  const isPostDisabled = $derived(!content.trim() || wordCount > maxWords || isPosting);
  const initial = $derived(($currentUser?.name ?? 'U').charAt(0).toUpperCase());

  onMount(async () => {
    try {
      categories = await threadApi.categories();
    } catch {
      // Fallback default categories
      categories = [
        { id: '1', name: 'Technology' },
        { id: '2', name: 'Gaming' },
        { id: '3', name: 'Sports' },
        { id: '4', name: 'Entertainment' },
      ];
    }
  });

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    if (isPostDisabled) return;

    isPosting = true;
    errorMsg = '';

    let scheduledAt = '';
    if (isScheduling && scheduledDate) {
      const timeVal = scheduledTime || '12:00';
      scheduledAt = new Date(`${scheduledDate}T${timeVal}`).toISOString();
    }

    try {
      const cleanPollOptions = showPoll
        ? pollOptions.map((o) => o.trim()).filter((o) => o.length > 0)
        : [];
      if (showPoll && cleanPollOptions.length < 2) {
        errorMsg = 'Poll must have at least 2 options';
        isPosting = false;
        return;
      }

      const thread = await threadApi.create({
        content: content.trim(),
        replyPermission,
        viewPermission,
        categories: selectedCategory ? [selectedCategory] : [],
        scheduledAt: scheduledAt || undefined,
        parentId: parentId || undefined,
        media: mediaItems.length > 0 ? mediaItems : undefined,
        poll: cleanPollOptions.length >= 2 ? { options: cleanPollOptions, durationMinutes: pollDurationMinutes } : undefined,
      });

      content = '';
      viewPermission = 'everyone';
      selectedCategory = '';
      isScheduling = false;
      scheduledDate = '';
      scheduledTime = '';
      mediaItems = [];
      showPoll = false;
      pollOptions = ['', ''];
      pollDurationMinutes = 1440;
      onCreated?.(thread);
    } catch (err: any) {
      errorMsg = err.message || 'Failed to post thread';
    } finally {
      isPosting = false;
    }
  }

  async function handleMediaSelected(e: Event) {
    const input = e.target as HTMLInputElement;
    const files = Array.from(input.files || []);
    if (files.length === 0) return;

    const remaining = 4 - mediaItems.length;
    if (remaining <= 0) {
      errorMsg = 'Maximum 4 media attachments allowed';
      input.value = '';
      return;
    }

    uploadingMedia = true;
    errorMsg = '';
    try {
      for (const file of files.slice(0, remaining)) {
        const uploaded = await uploadChatMedia(file);
        mediaItems = [...mediaItems, uploaded];
      }
    } catch (err: any) {
      errorMsg = err.message || 'Failed to upload media';
    } finally {
      uploadingMedia = false;
      input.value = '';
    }
  }

  function removeMedia(idx: number) {
    mediaItems = mediaItems.filter((_, i) => i !== idx);
  }

  function addPollOption() {
    if (pollOptions.length < 4) {
      pollOptions = [...pollOptions, ''];
    }
  }

  function removePollOption(idx: number) {
    if (pollOptions.length > 2) {
      pollOptions = pollOptions.filter((_, i) => i !== idx);
    }
  }
</script>

<form class="create-thread-form" onsubmit={handleSubmit}>
  {#if errorMsg}
    <div class="error-banner">{errorMsg}</div>
  {/if}

  <div class="input-row">
    <!-- User Avatar -->
    <div class="avatar-wrap">
      {#if $currentUser?.profilePictureUrl}
        <img src={$currentUser.profilePictureUrl} alt="" class="avatar" />
      {:else}
        <div class="avatar fallback">{initial}</div>
      {/if}
    </div>

    <!-- Textarea -->
    <div class="textarea-wrap">
      <div class="textarea-anchor">
        <textarea
          bind:this={textareaEl}
          bind:value={content}
          oninput={handleContentInput}
          onblur={() => setTimeout(() => { showMentions = false; }, 180)}
          {placeholder}
          rows="3"
          maxlength="1000"
        ></textarea>

        {#if showMentions && mentionSuggestions.length > 0}
          <div class="mention-dropdown">
            {#each mentionSuggestions as u (u.userId)}
              <button type="button" class="mention-item" onmousedown={() => selectMention(u)}>
                {#if u.avatarUrl}
                  <img src={u.avatarUrl} alt="" class="mention-avatar" />
                {:else}
                  <div class="mention-avatar fallback">{u.name.charAt(0).toUpperCase()}</div>
                {/if}
                <div class="mention-meta">
                  <span class="mention-name">{u.name}</span>
                  <span class="mention-handle">@{u.username}</span>
                </div>
              </button>
            {/each}
          </div>
        {/if}
      </div>

      <!-- Options Row (Categories & Permissions) -->
      <div class="options-bar">
        <!-- Category selector -->
        <div class="select-group">
          <label for="cat-select" class="sr-only">Category</label>
          <select id="cat-select" bind:value={selectedCategory}>
            <option value="">No Category</option>
            {#each categories as cat}
              <option value={cat.name}>{cat.name}</option>
            {/each}
          </select>
        </div>

        <div class="select-group">
          <label for="view-perm-select" class="sr-only">Who can see</label>
          <select id="view-perm-select" bind:value={viewPermission}>
            <option value="everyone">Everyone can see</option>
            <option value="only_me">Only you can see</option>
          </select>
        </div>

        <!-- Reply Permission selector -->
        <div class="select-group">
          <label for="perm-select" class="sr-only">Who can reply</label>
          <select id="perm-select" bind:value={replyPermission}>
            <option value="everyone">Everyone can reply</option>
            <option value="following">Accounts you follow</option>
            <option value="verified">Verified accounts only</option>
            <option value="only_me">Only you can reply</option>
          </select>
        </div>

        <!-- Schedule toggle button -->
        <button
          type="button"
          class="schedule-btn"
          class:active={isScheduling}
          onclick={() => (isScheduling = !isScheduling)}
          title="Schedule thread"
        >
          <svg viewBox="0 0 24 24" class="svg-icon">
            <circle cx="12" cy="12" r="10" />
            <polyline points="12 6 12 12 16 14" />
          </svg>
          <span>Schedule</span>
        </button>

        <input
          type="file"
          accept="image/jpeg,image/png,image/gif,image/webp,video/mp4,video/webm"
          multiple
          hidden
          bind:this={mediaInput}
          onchange={handleMediaSelected}
        />

        <button
          type="button"
          class="schedule-btn"
          disabled={uploadingMedia || mediaItems.length >= 4}
          onclick={() => mediaInput?.click()}
          title="Add media"
        >
          <svg viewBox="0 0 24 24" class="svg-icon">
            <rect x="3" y="3" width="18" height="18" rx="2" ry="2" />
            <circle cx="8.5" cy="8.5" r="1.5" />
            <polyline points="21 15 16 10 5 21" />
          </svg>
          <span>{uploadingMedia ? 'Uploading...' : `Media (${mediaItems.length}/4)`}</span>
        </button>

        <button
          type="button"
          class="schedule-btn"
          class:active={showPoll}
          onclick={() => (showPoll = !showPoll)}
          title="Create poll"
        >
          <svg viewBox="0 0 24 24" class="svg-icon">
            <line x1="18" y1="20" x2="18" y2="10" />
            <line x1="12" y1="20" x2="12" y2="4" />
            <line x1="6" y1="20" x2="6" y2="14" />
          </svg>
          <span>Poll</span>
        </button>
      </div>

      {#if mediaItems.length > 0}
        <div class="media-preview-grid">
          {#each mediaItems as item, idx (item.url)}
            <div class="media-preview-item">
              {#if item.mediaType === 'video'}
                <video src={item.url} controls class="preview-media">
                  <track kind="captions" />
                </video>
              {:else}
                <img src={item.url} alt="" class="preview-media" />
              {/if}
              <button type="button" class="remove-media-btn" onclick={() => removeMedia(idx)} aria-label="Remove media">
                ✕
              </button>
            </div>
          {/each}
        </div>
      {/if}

      {#if showPoll}
        <div class="poll-builder">
          <div class="poll-builder-head">
            <span>Poll Options</span>
            <select bind:value={pollDurationMinutes} class="poll-duration-select">
              <option value={60}>1 hour</option>
              <option value={1440}>1 day</option>
              <option value={4320}>3 days</option>
              <option value={10080}>7 days</option>
            </select>
          </div>
          {#each pollOptions as _, idx (idx)}
            <div class="poll-opt-row">
              <input
                type="text"
                bind:value={pollOptions[idx]}
                maxlength="100"
                placeholder={`Choice ${idx + 1}`}
                class="poll-opt-input"
              />
              {#if pollOptions.length > 2}
                <button type="button" class="poll-opt-remove" onclick={() => removePollOption(idx)} aria-label="Remove choice">
                  ✕
                </button>
              {/if}
            </div>
          {/each}
          {#if pollOptions.length < 4}
            <button type="button" class="poll-add-opt" onclick={addPollOption}>+ Add choice</button>
          {/if}
        </div>
      {/if}

      <!-- Schedule inputs (if active) -->
      {#if isScheduling}
        <div class="schedule-inputs">
          <label>
            Date:
            <input type="date" bind:value={scheduledDate} min={new Date().toISOString().split('T')[0]} />
          </label>
          <label>
            Time:
            <input type="time" bind:value={scheduledTime} />
          </label>
        </div>
      {/if}

      <!-- Bottom controls (Counter + Submit) -->
      <div class="bottom-bar">
        <div class="counter-wrap">
          <WordCounter count={wordCount} max={maxWords} />
        </div>

        <button type="submit" class="submit-btn" disabled={isPostDisabled}>
          {isPosting ? 'Posting...' : isScheduling ? 'Schedule' : 'Post'}
        </button>
      </div>
    </div>
  </div>
</form>

<style lang="scss">
  .create-thread-form {
    padding: 1rem;
    border-bottom: 1px solid var(--border);
    background: transparent;
  }

  .error-banner {
    padding: 0.5rem 0.75rem;
    margin-bottom: 0.75rem;
    background: rgba(239, 68, 68, 0.1);
    color: #ef4444;
    border-radius: 8px;
    font-size: 0.85rem;
  }

  .input-row {
    display: flex;
    gap: 0.75rem;
  }

  .avatar-wrap {
    flex-shrink: 0;
  }

  .avatar {
    width: 40px;
    height: 40px;
    border-radius: 50%;
    object-fit: cover;

    &.fallback {
      display: grid;
      place-items: center;
      background: var(--primary);
      color: #fff;
      font-weight: 800;
    }
  }

  .textarea-wrap {
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  textarea {
    width: 100%;
    border: none;
    background: transparent;
    color: var(--text);
    font-family: inherit;
    font-size: 1.1rem;
    resize: none;
    outline: none;
    line-height: 1.4;

    &::placeholder {
      color: var(--text-muted);
    }
  }

  .options-bar {
    display: flex;
    gap: 0.5rem;
    align-items: center;
    flex-wrap: wrap;
    padding-top: 0.35rem;
    border-top: 1px solid rgba(0, 0, 0, 0.05);

    :global([data-theme='dark']) & {
      border-top-color: rgba(255, 255, 255, 0.05);
    }
  }

  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    padding: 0;
    margin: -1px;
    overflow: hidden;
    clip: rect(0, 0, 0, 0);
    border: 0;
  }

  select {
    background: var(--bg);
    color: var(--primary);
    border: 1px solid var(--border);
    border-radius: 999px;
    padding: 0.25rem 0.65rem;
    font-size: 0.8rem;
    font-weight: 700;
    cursor: pointer;
    outline: none;

    &:hover {
      background: var(--border);
    }
  }

  .schedule-btn {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    background: none;
    border: 1px solid var(--border);
    border-radius: 999px;
    padding: 0.25rem 0.65rem;
    font-size: 0.8rem;
    font-weight: 700;
    color: var(--text-muted);
    cursor: pointer;

    &:hover,
    &.active {
      color: var(--primary);
      border-color: var(--primary);
      background: rgba(29, 155, 240, 0.08);
    }

    .svg-icon {
      width: 14px;
      height: 14px;
      fill: none;
      stroke: currentColor;
      stroke-width: 2;
    }
  }

  .schedule-inputs {
    display: flex;
    gap: 1rem;
    padding: 0.5rem;
    background: var(--border);
    border-radius: 8px;
    font-size: 0.85rem;

    label {
      display: flex;
      align-items: center;
      gap: 0.35rem;
      color: var(--text-muted);
    }

    input {
      padding: 0.2rem 0.4rem;
      border: 1px solid var(--border);
      border-radius: 4px;
      background: var(--bg);
      color: var(--text);
    }
  }

  .bottom-bar {
    display: flex;
    justify-content: flex-end;
    align-items: center;
    gap: 0.85rem;
    margin-top: 0.5rem;
  }

  .submit-btn {
    padding: 0.45rem 1.15rem;
    border: none;
    border-radius: 999px;
    background: var(--primary);
    color: #fff;
    font-weight: 700;
    font-size: 0.9rem;
    cursor: pointer;
    transition: opacity 0.15s ease;

    &:disabled {
      opacity: 0.5;
      cursor: not-allowed;
    }

    &:hover:not(:disabled) {
      opacity: 0.9;
    }
  }

  .media-preview-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(120px, 1fr));
    gap: 0.5rem;
    margin-top: 0.35rem;
  }

  .media-preview-item {
    position: relative;
    border-radius: 10px;
    overflow: hidden;
    border: 1px solid var(--border);
    aspect-ratio: 16 / 10;
    background: #000;
  }

  .preview-media {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }

  .remove-media-btn {
    position: absolute;
    top: 6px;
    right: 6px;
    width: 24px;
    height: 24px;
    border-radius: 50%;
    border: none;
    background: rgba(0, 0, 0, 0.7);
    color: #fff;
    cursor: pointer;
    font-size: 0.75rem;
    display: grid;
    place-items: center;
  }

  .poll-builder {
    border: 1px solid var(--border);
    border-radius: 12px;
    padding: 0.75rem;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    margin-top: 0.35rem;
  }

  .poll-builder-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: 0.85rem;
    font-weight: 600;
  }

  .poll-duration-select {
    padding: 0.25rem 0.5rem;
    border-radius: 8px;
    border: 1px solid var(--border);
    background: var(--bg);
    color: var(--text);
    font-size: 0.8rem;
  }

  .poll-opt-row {
    display: flex;
    gap: 0.4rem;
    align-items: center;
  }

  .poll-opt-input {
    flex: 1;
    padding: 0.45rem 0.65rem;
    border-radius: 8px;
    border: 1px solid var(--border);
    background: transparent;
    color: var(--text);
    font-size: 0.88rem;
  }

  .poll-opt-remove {
    background: none;
    border: none;
    color: var(--muted);
    cursor: pointer;
    padding: 0.25rem 0.4rem;
  }

  .poll-add-opt {
    align-self: flex-start;
    background: none;
    border: none;
    color: var(--primary);
    font-size: 0.85rem;
    font-weight: 600;
    cursor: pointer;
    padding: 0.2rem 0;
  }

  .textarea-anchor {
    position: relative;
  }

  .mention-dropdown {
    position: absolute;
    left: 0;
    right: 0;
    top: 100%;
    z-index: 40;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 12px;
    box-shadow: 0 8px 24px rgba(0, 0, 0, 0.18);
    max-height: 220px;
    overflow-y: auto;
  }

  .mention-item {
    width: 100%;
    display: flex;
    align-items: center;
    gap: 0.65rem;
    padding: 0.55rem 0.75rem;
    border: none;
    background: none;
    color: var(--text);
    text-align: left;
    cursor: pointer;

    &:hover {
      background: rgba(128, 128, 128, 0.12);
    }
  }

  .mention-avatar {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    object-fit: cover;
    flex-shrink: 0;

    &.fallback {
      display: grid;
      place-items: center;
      background: var(--primary);
      color: #fff;
      font-weight: 700;
      font-size: 0.85rem;
    }
  }

  .mention-meta {
    display: flex;
    flex-direction: column;
  }

  .mention-name {
    font-weight: 700;
    font-size: 0.88rem;
  }

  .mention-handle {
    font-size: 0.8rem;
    color: var(--muted);
  }
</style>
