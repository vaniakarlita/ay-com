<script lang="ts">
  import { onMount } from 'svelte';
  import {
    exploreApi,
    messageApi,
    uploadChatMedia,
    type ChatMessage,
    type Conversation,
    type SuggestedUser,
  } from './api';
  import { navigate } from './router';
  import { connectChatWS, closeChatWS, onChatEvent, onChatReconnect, wsConnected } from './stores/chat';
  import { currentUser } from './user';

  let conversations = $state<Conversation[]>([]);
  let activeConv = $state<Conversation | null>(null);
  let messages = $state<ChatMessage[]>([]);
  let loadingConvs = $state(false);
  let loadingMsgs = $state(false);
  let hasMoreMsgs = $state(false);
  let msgCursor = $state('');
  let errorMsg = $state('');

  let searchQuery = $state('');
  let searchResults = $state<ChatMessage[]>([]);
  let isSearchingMsgs = $state(false);

  let draftText = $state('');
  let draftMediaUrl = $state('');
  let draftMediaType = $state('');
  let uploadingMedia = $state(false);
  let sending = $state(false);

  let showNewChatModal = $state(false);
  let newChatMode = $state<'direct' | 'group'>('direct');
  let groupName = $state('');
  let userQuery = $state('');
  let userSuggestions = $state<SuggestedUser[]>([]);
  let selectedUsers = $state<SuggestedUser[]>([]);
  let searchingUsers = $state(false);

  let showParticipantsModal = $state(false);
  let addMemberQuery = $state('');
  let addMemberSuggestions = $state<SuggestedUser[]>([]);

  let nowMs = $state(Date.now());
  let mediaInput: HTMLInputElement;
  let messagesScrollEl: HTMLDivElement;

  const myUserId = $derived($currentUser?.userId ?? '');

  onMount(() => {
    loadConversations();
    connectChatWS();

    const tick = setInterval(() => {
      nowMs = Date.now();
    }, 1000);

    const offEvent = onChatEvent((ev) => {
      if (ev.type === 'message') {
        const incoming = ev.message;
        if (activeConv && incoming.conversationId === activeConv.id) {
          const existingIdx = messages.findIndex(
            (m) => m.id === incoming.id || (incoming.clientId && m.clientId === incoming.clientId && m.senderId === incoming.senderId)
          );
          if (existingIdx >= 0) {
            messages[existingIdx] = incoming;
            messages = [...messages];
          } else {
            messages = [...messages, incoming];
            scrollToBottom();
          }
        }
        loadConversations(searchQuery);
      } else if (ev.type === 'unsend') {
        if (activeConv && ev.conversationId === activeConv.id) {
          messages = messages.map((m) =>
            m.id === ev.messageId
              ? { ...m, isUnsent: true, content: '', mediaUrl: '', mediaType: '', sharedThreadId: '', sharedThread: undefined }
              : m
          );
        }
        loadConversations(searchQuery);
      } else if (ev.type === 'conversation_updated') {
        loadConversations(searchQuery);
        if (activeConv && ev.conversationId === activeConv.id) {
          refreshActiveConversation();
        }
      }
    });

    const offReconnect = onChatReconnect(async () => {
      await loadConversations(searchQuery);
      if (activeConv) {
        const last = messages.filter((m) => !m.pending).at(-1);
        if (last) {
          try {
            const res = await messageApi.listMessages(activeConv.id, { after: last.createdAt, limit: 50 });
            if (res.messages && res.messages.length > 0) {
              const seen = new Set(messages.map((m) => m.id));
              const missed = res.messages.filter((m) => !seen.has(m.id));
              if (missed.length > 0) {
                messages = [...messages, ...missed];
                scrollToBottom();
              }
            }
          } catch {
            return;
          }
        }
      }
    });

    return () => {
      clearInterval(tick);
      offEvent();
      offReconnect();
      closeChatWS();
    };
  });

  function scrollToBottom() {
    setTimeout(() => {
      if (messagesScrollEl) {
        messagesScrollEl.scrollTop = messagesScrollEl.scrollHeight;
      }
    }, 30);
  }

  async function loadConversations(q = '') {
    loadingConvs = true;
    try {
      const res = await messageApi.listConversations(q);
      conversations = res.conversations || [];
    } catch (err: any) {
      errorMsg = err.message || 'Failed to load conversations';
    } finally {
      loadingConvs = false;
    }
  }

  async function refreshActiveConversation() {
    if (!activeConv) return;
    try {
      const res = await messageApi.getConversation(activeConv.id);
      activeConv = res.conversation;
    } catch {
      activeConv = null;
    }
  }

  async function selectConversation(c: Conversation) {
    activeConv = c;
    messages = [];
    msgCursor = '';
    hasMoreMsgs = false;
    errorMsg = '';
    await loadMessages(true);
    scrollToBottom();
  }

  async function loadMessages(reset = true) {
    if (!activeConv) return;
    loadingMsgs = true;
    try {
      const res = await messageApi.listMessages(activeConv.id, {
        cursor: reset ? '' : msgCursor,
        limit: 30,
      });
      const fetched = [...(res.messages || [])].reverse();
      if (reset) {
        messages = fetched;
      } else {
        messages = [...fetched, ...messages];
      }
      msgCursor = res.nextCursor || '';
      hasMoreMsgs = res.hasMore;
    } catch (err: any) {
      errorMsg = err.message || 'Failed to load messages';
    } finally {
      loadingMsgs = false;
    }
  }

  async function handleSearch(e: Event) {
    e.preventDefault();
    await loadConversations(searchQuery);
    if (searchQuery.trim()) {
      isSearchingMsgs = true;
      try {
        const res = await messageApi.searchMessages(searchQuery.trim());
        searchResults = res.messages || [];
      } catch {
        searchResults = [];
      } finally {
        isSearchingMsgs = false;
      }
    } else {
      searchResults = [];
    }
  }

  async function handleMediaPick(e: Event) {
    const input = e.target as HTMLInputElement;
    if (!input.files || input.files.length === 0) return;
    uploadingMedia = true;
    errorMsg = '';
    try {
      const res = await uploadChatMedia(input.files[0]);
      draftMediaUrl = res.url;
      draftMediaType = res.mediaType;
    } catch (err: any) {
      errorMsg = err.message || 'Media upload failed';
    } finally {
      uploadingMedia = false;
      input.value = '';
    }
  }

  async function handleSend(e: Event) {
    e.preventDefault();
    if (!activeConv) return;
    const text = draftText.trim();
    if (!text && !draftMediaUrl) return;

    const clientId = crypto.randomUUID();
    const optimistic: ChatMessage = {
      id: 'temp-' + clientId,
      conversationId: activeConv.id,
      senderId: myUserId,
      content: text,
      mediaUrl: draftMediaUrl,
      mediaType: draftMediaType,
      sharedThreadId: '',
      isUnsent: false,
      clientId,
      createdAt: new Date().toISOString(),
      pending: true,
    };

    messages = [...messages, optimistic];
    scrollToBottom();

    const sentText = text;
    const sentMedia = draftMediaUrl;
    const sentMediaType = draftMediaType;
    draftText = '';
    draftMediaUrl = '';
    draftMediaType = '';
    sending = true;
    errorMsg = '';

    try {
      const res = await messageApi.sendMessage(activeConv.id, {
        content: sentText,
        mediaUrl: sentMedia,
        mediaType: sentMediaType,
        clientId,
      });
      const idx = messages.findIndex((m) => m.clientId === clientId);
      if (idx >= 0) {
        messages[idx] = res.message;
        messages = [...messages];
      }
      loadConversations(searchQuery);
    } catch (err: any) {
      messages = messages.filter((m) => m.clientId !== clientId);
      errorMsg = err.message || 'Failed to send message';
    } finally {
      sending = false;
    }
  }

  async function handleUnsend(m: ChatMessage) {
    try {
      await messageApi.unsendMessage(m.id);
      messages = messages.map((item) =>
        item.id === m.id
          ? { ...item, isUnsent: true, content: '', mediaUrl: '', mediaType: '', sharedThreadId: '', sharedThread: undefined }
          : item
      );
      loadConversations(searchQuery);
    } catch (err: any) {
      errorMsg = err.message || 'Cannot unsend message';
    }
  }

  async function handleDeleteConversation() {
    if (!activeConv) return;
    if (!confirm('Delete this conversation from your chat history?')) return;
    try {
      await messageApi.deleteConversation(activeConv.id);
      activeConv = null;
      messages = [];
      await loadConversations(searchQuery);
    } catch (err: any) {
      errorMsg = err.message || 'Failed to delete conversation';
    }
  }

  async function searchUsersForChat(q: string) {
    userQuery = q;
    if (!q.trim()) {
      userSuggestions = [];
      return;
    }
    searchingUsers = true;
    try {
      const res = await exploreApi.suggest(q.trim());
      userSuggestions = (res.users || []).filter((u) => u.userId !== myUserId);
    } catch {
      userSuggestions = [];
    } finally {
      searchingUsers = false;
    }
  }

  async function startDirectChat(user: SuggestedUser) {
    try {
      const res = await messageApi.createDirect(user.userId);
      showNewChatModal = false;
      userQuery = '';
      userSuggestions = [];
      await loadConversations(searchQuery);
      await selectConversation(res.conversation);
    } catch (err: any) {
      errorMsg = err.message || 'Cannot start conversation with this user';
      showNewChatModal = false;
    }
  }

  function toggleGroupUser(u: SuggestedUser) {
    if (selectedUsers.some((s) => s.userId === u.userId)) {
      selectedUsers = selectedUsers.filter((s) => s.userId !== u.userId);
    } else {
      selectedUsers = [...selectedUsers, u];
    }
  }

  async function createGroupChat() {
    if (!groupName.trim() || selectedUsers.length === 0) return;
    try {
      const res = await messageApi.createGroup(
        groupName.trim(),
        selectedUsers.map((u) => u.userId)
      );
      showNewChatModal = false;
      groupName = '';
      selectedUsers = [];
      userQuery = '';
      userSuggestions = [];
      await loadConversations(searchQuery);
      await selectConversation(res.conversation);
    } catch (err: any) {
      errorMsg = err.message || 'Failed to create group';
    }
  }

  async function searchUsersToAdd(q: string) {
    addMemberQuery = q;
    if (!q.trim()) {
      addMemberSuggestions = [];
      return;
    }
    try {
      const res = await exploreApi.suggest(q.trim());
      const currentIDs = new Set((activeConv?.participants || []).map((p) => p.userId));
      addMemberSuggestions = (res.users || []).filter((u) => !currentIDs.has(u.userId));
    } catch {
      addMemberSuggestions = [];
    }
  }

  async function addMember(userId: string) {
    if (!activeConv) return;
    try {
      await messageApi.addParticipant(activeConv.id, userId);
      addMemberQuery = '';
      addMemberSuggestions = [];
      await refreshActiveConversation();
    } catch (err: any) {
      errorMsg = err.message || 'Failed to add member';
    }
  }

  async function removeMember(userId: string) {
    if (!activeConv) return;
    try {
      await messageApi.removeParticipant(activeConv.id, userId);
      if (userId === myUserId) {
        showParticipantsModal = false;
        activeConv = null;
        messages = [];
        await loadConversations(searchQuery);
      } else {
        await refreshActiveConversation();
      }
    } catch (err: any) {
      errorMsg = err.message || 'Failed to remove member';
    }
  }

  function getConversationTitle(c: Conversation): string {
    if (c.isGroup) return c.name || 'Group Chat';
    const other = c.participants.find((p) => p.userId !== myUserId);
    return other ? other.name : 'Direct Message';
  }

  function getConversationSubtitle(c: Conversation): string {
    if (c.isGroup) return `${c.participants.length} members`;
    const other = c.participants.find((p) => p.userId !== myUserId);
    return other ? `@${other.username}` : '';
  }

  function getConversationAvatar(c: Conversation): string {
    if (c.isGroup) return '';
    const other = c.participants.find((p) => p.userId !== myUserId);
    return other?.profilePictureUrl || '';
  }

  function getSenderName(senderId: string): string {
    if (!activeConv) return 'User';
    const p = activeConv.participants.find((item) => item.userId === senderId);
    return p ? p.name : 'User';
  }

  function canUnsend(m: ChatMessage): boolean {
    if (m.pending || m.isUnsent || m.senderId !== myUserId) return false;
    const created = new Date(m.createdAt).getTime();
    return nowMs - created <= 60_000;
  }

  function formatTime(iso: string): string {
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return '';
    return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
  }
</script>

<div class="messages-shell" class:has-active={!!activeConv}>
  <aside class="conv-pane">
    <div class="pane-header">
      <div class="header-top">
        <h2>Messages</h2>
        <span class="ws-dot" class:online={$wsConnected} title={$wsConnected ? 'Connected' : 'Reconnecting...'}></span>
      </div>
      <button
        type="button"
        class="btn btn-primary btn-sm"
        onclick={() => { showNewChatModal = true; newChatMode = 'direct'; }}
      >
        + New Chat
      </button>
    </div>

    <form class="search-form" onsubmit={handleSearch}>
      <input
        type="text"
        placeholder="Search chats or messages..."
        bind:value={searchQuery}
      />
      {#if searchQuery}
        <button type="button" class="btn-clear" onclick={() => { searchQuery = ''; searchResults = []; loadConversations(''); }}>✕</button>
      {/if}
    </form>

    {#if searchResults.length > 0}
      <div class="search-section-label">Matching Messages ({searchResults.length})</div>
      <div class="search-msg-results">
        {#each searchResults as sr (sr.id)}
          <button
            type="button"
            class="search-msg-item"
            onclick={() => {
              const found = conversations.find((c) => c.id === sr.conversationId);
              if (found) selectConversation(found);
            }}
          >
            <div class="sr-content">{sr.content}</div>
            <div class="sr-time">{formatTime(sr.createdAt)}</div>
          </button>
        {/each}
      </div>
    {:else if isSearchingMsgs}
      <div class="hint-text">Searching messages...</div>
    {/if}

    <div class="conv-list">
      {#if loadingConvs && conversations.length === 0}
        <div class="hint-text">Loading conversations...</div>
      {:else if conversations.length === 0}
        <div class="hint-text">No conversations yet. Start a new chat!</div>
      {:else}
        {#each conversations as c (c.id)}
          <button
            type="button"
            class="conv-item"
            class:selected={activeConv?.id === c.id}
            onclick={() => selectConversation(c)}
          >
            <div class="conv-avatar">
              {#if getConversationAvatar(c)}
                <img src={getConversationAvatar(c)} alt="" />
              {:else}
                <span>{getConversationTitle(c).charAt(0).toUpperCase()}</span>
              {/if}
            </div>
            <div class="conv-meta">
              <div class="conv-title-row">
                <span class="conv-title">{getConversationTitle(c)}</span>
                {#if c.lastMessage}
                  <span class="conv-time">{formatTime(c.lastMessage.createdAt)}</span>
                {/if}
              </div>
              <div class="conv-preview">
                {#if c.lastMessage}
                  {#if c.lastMessage.isUnsent}
                    <em>Message unsent</em>
                  {:else if c.lastMessage.content}
                    {c.lastMessage.content}
                  {:else if c.lastMessage.mediaUrl}
                    [Media attachment]
                  {:else if c.lastMessage.sharedThreadId}
                    [Shared thread]
                  {/if}
                {:else}
                  {getConversationSubtitle(c)}
                {/if}
              </div>
            </div>
          </button>
        {/each}
      {/if}
    </div>
  </aside>

  <section class="chat-pane">
    {#if errorMsg}
      <div class="alert-error">{errorMsg}</div>
    {/if}

    {#if !activeConv}
      <div class="empty-chat">
        <h3>Select a conversation</h3>
        <p>Choose an existing chat or start a new 1:1 or group conversation.</p>
      </div>
    {:else}
      <header class="chat-header">
        <div class="chat-header-left">
          <button type="button" class="btn-back-mobile" onclick={() => { activeConv = null; }}>←</button>
          <div>
            <h3>{getConversationTitle(activeConv)}</h3>
            <span class="chat-sub">{getConversationSubtitle(activeConv)}</span>
          </div>
        </div>
        <div class="chat-header-actions">
          {#if activeConv.isGroup}
            <button type="button" class="btn btn-outline btn-sm" onclick={() => { showParticipantsModal = true; }}>
              Members ({activeConv.participants.length})
            </button>
          {/if}
          <button type="button" class="btn btn-danger-outline btn-sm" onclick={handleDeleteConversation}>
            Delete Chat
          </button>
        </div>
      </header>

      <div class="messages-scroll" bind:this={messagesScrollEl}>
        {#if hasMoreMsgs}
          <div class="load-more-wrap">
            <button type="button" class="btn btn-outline btn-sm" disabled={loadingMsgs} onclick={() => loadMessages(false)}>
              {loadingMsgs ? 'Loading...' : 'Load older messages'}
            </button>
          </div>
        {/if}

        {#if loadingMsgs && messages.length === 0}
          <div class="hint-text">Loading messages...</div>
        {:else if messages.length === 0}
          <div class="hint-text">No messages yet. Say hello!</div>
        {:else}
          {#each messages as m (m.id)}
            {@const isMine = m.senderId === myUserId}
            <div class="msg-row" class:mine={isMine}>
              <div class="msg-bubble" class:mine={isMine} class:unsent={m.isUnsent} class:pending={m.pending}>
                {#if activeConv.isGroup && !isMine}
                  <div class="msg-sender">{getSenderName(m.senderId)}</div>
                {/if}

                {#if m.isUnsent}
                  <div class="unsent-label">Message unsent</div>
                {:else}
                  {#if m.mediaUrl}
                    {#if m.mediaType === 'video'}
                      <video src={m.mediaUrl} controls class="msg-media"></video>
                    {:else}
                      <img src={m.mediaUrl} alt="Chat media" class="msg-media" />
                    {/if}
                  {/if}

                  {#if m.sharedThread}
                    {#if m.sharedThread.available}
                      <button type="button" class="shared-thread-card" onclick={() => navigate(`/thread/${m.sharedThread?.id}`)}>
                        <div class="st-author">{m.sharedThread.authorName} @{m.sharedThread.authorUsername}</div>
                        <div class="st-content">{m.sharedThread.content}</div>
                      </button>
                    {:else}
                      <div class="shared-thread-unavailable">
                        {m.sharedThread.reason || 'Thread tidak tersedia'}
                      </div>
                    {/if}
                  {:else if m.sharedThreadId}
                    <button type="button" class="shared-thread-card" onclick={() => navigate(`/thread/${m.sharedThreadId}`)}>
                      <div class="st-author">Shared Thread</div>
                      <div class="st-content">Click to view thread</div>
                    </button>
                  {/if}

                  {#if m.content}
                    <div class="msg-text">{m.content}</div>
                  {/if}
                {/if}

                <div class="msg-footer">
                  <span class="msg-time">{formatTime(m.createdAt)}</span>
                  {#if canUnsend(m)}
                    <button type="button" class="btn-unsend" onclick={() => handleUnsend(m)}>Unsend</button>
                  {/if}
                </div>
              </div>
            </div>
          {/each}
        {/if}
      </div>

      {#if draftMediaUrl}
        <div class="draft-media-bar">
          <span>Media attached ({draftMediaType})</span>
          <button type="button" onclick={() => { draftMediaUrl = ''; draftMediaType = ''; }}>Remove</button>
        </div>
      {/if}

      <form class="composer" onsubmit={handleSend}>
        <input
          type="file"
          accept="image/*,video/mp4,video/webm"
          bind:this={mediaInput}
          onchange={handleMediaPick}
          style="display:none"
        />
        <button
          type="button"
          class="btn-attach"
          disabled={uploadingMedia}
          onclick={() => mediaInput.click()}
          title="Attach image, GIF, or video"
          aria-label="Attach image, GIF, or video"
        >
          {#if uploadingMedia}
            ...
          {:else}
            <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="M21.44 11.05l-9.19 9.19a6 6 0 0 1-8.49-8.49l9.19-9.19a4 4 0 0 1 5.66 5.66l-9.2 9.19a2 2 0 0 1-2.83-2.83l8.49-8.48" />
            </svg>
          {/if}
        </button>
        <input
          type="text"
          class="composer-input"
          placeholder="Start a new message..."
          bind:value={draftText}
          maxlength="2000"
        />
        <button type="submit" class="btn btn-primary btn-sm" disabled={sending || uploadingMedia || (!draftText.trim() && !draftMediaUrl)}>
          Send
        </button>
      </form>
    {/if}
  </section>
</div>

{#if showNewChatModal}
  <div class="modal-overlay" onclick={() => { showNewChatModal = false; }} role="presentation">
    <div class="modal-card" onclick={(e) => e.stopPropagation()} role="dialog" aria-modal="true">
      <div class="modal-head">
        <h3>New Conversation</h3>
        <button type="button" class="btn-close" onclick={() => { showNewChatModal = false; }}>✕</button>
      </div>

      <div class="mode-tabs">
        <button type="button" class:active={newChatMode === 'direct'} onclick={() => { newChatMode = 'direct'; }}>1:1 Chat</button>
        <button type="button" class:active={newChatMode === 'group'} onclick={() => { newChatMode = 'group'; }}>Group Chat</button>
      </div>

      {#if newChatMode === 'group'}
        <input type="text" class="modal-input" placeholder="Group name..." bind:value={groupName} maxlength="100" />
        {#if selectedUsers.length > 0}
          <div class="selected-chips">
            {#each selectedUsers as su (su.userId)}
              <span class="chip">
                @{su.username}
                <button type="button" onclick={() => toggleGroupUser(su)}>✕</button>
              </span>
            {/each}
          </div>
        {/if}
      {/if}

      <input
        type="text"
        class="modal-input"
        placeholder="Search people by name or username..."
        value={userQuery}
        oninput={(e) => searchUsersForChat((e.target as HTMLInputElement).value)}
      />

      <div class="user-results">
        {#if searchingUsers}
          <div class="hint-text">Searching...</div>
        {:else}
          {#each userSuggestions as u (u.userId)}
            <button
              type="button"
              class="user-row"
              onclick={() => newChatMode === 'direct' ? startDirectChat(u) : toggleGroupUser(u)}
            >
              <div class="user-row-info">
                <strong>{u.name}</strong>
                <span>@{u.username}</span>
              </div>
              {#if newChatMode === 'group'}
                <span>{selectedUsers.some((s) => s.userId === u.userId) ? '✓ Added' : '+ Select'}</span>
              {/if}
            </button>
          {/each}
        {/if}
      </div>

      {#if newChatMode === 'group'}
        <div class="modal-foot">
          <button
            type="button"
            class="btn btn-primary"
            disabled={!groupName.trim() || selectedUsers.length === 0}
            onclick={createGroupChat}
          >
            Create Group ({selectedUsers.length})
          </button>
        </div>
      {/if}
    </div>
  </div>
{/if}

{#if showParticipantsModal && activeConv}
  <div class="modal-overlay" onclick={() => { showParticipantsModal = false; }} role="presentation">
    <div class="modal-card" onclick={(e) => e.stopPropagation()} role="dialog" aria-modal="true">
      <div class="modal-head">
        <h3>Group Members</h3>
        <button type="button" class="btn-close" onclick={() => { showParticipantsModal = false; }}>✕</button>
      </div>

      {#if activeConv.createdBy === myUserId}
        <input
          type="text"
          class="modal-input"
          placeholder="Add member by username..."
          value={addMemberQuery}
          oninput={(e) => searchUsersToAdd((e.target as HTMLInputElement).value)}
        />
        {#if addMemberSuggestions.length > 0}
          <div class="user-results small">
            {#each addMemberSuggestions as u (u.userId)}
              <button type="button" class="user-row" onclick={() => addMember(u.userId)}>
                <span>{u.name} (@{u.username})</span>
                <span>+ Add</span>
              </button>
            {/each}
          </div>
        {/if}
      {/if}

      <div class="user-results">
        {#each activeConv.participants as p (p.userId)}
          <div class="user-row static">
            <div class="user-row-info">
              <strong>{p.name} {p.userId === activeConv.createdBy ? '(Creator)' : ''}</strong>
              <span>@{p.username}</span>
            </div>
            {#if p.userId === myUserId}
              <button type="button" class="btn btn-danger-outline btn-sm" onclick={() => removeMember(p.userId)}>Leave</button>
            {:else if activeConv.createdBy === myUserId}
              <button type="button" class="btn btn-danger-outline btn-sm" onclick={() => removeMember(p.userId)}>Remove</button>
            {/if}
          </div>
        {/each}
      </div>
    </div>
  </div>
{/if}

<style lang="scss">
  $mobile: 680px;

  .messages-shell {
    display: grid;
    grid-template-columns: 320px 1fr;
    height: 100vh;
    border-right: 1px solid var(--border);
  }

  .conv-pane {
    display: flex;
    flex-direction: column;
    border-right: 1px solid var(--border);
    height: 100vh;
    overflow: hidden;
  }

  .pane-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 0.9rem 1rem;
    border-bottom: 1px solid var(--border);

    .header-top {
      display: flex;
      align-items: center;
      gap: 0.5rem;
    }

    h2 {
      margin: 0;
      font-size: 1.15rem;
      font-weight: 800;
    }
  }

  .ws-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: #ef4444;
    &.online {
      background: #10b981;
    }
  }

  .search-form {
    display: flex;
    align-items: center;
    padding: 0.6rem 0.85rem;
    border-bottom: 1px solid var(--border);
    gap: 0.4rem;

    input {
      flex: 1;
      padding: 0.45rem 0.75rem;
      border-radius: 9999px;
      border: 1px solid var(--border);
      background: transparent;
      color: var(--text);
      font-size: 0.88rem;
    }

    .btn-clear {
      background: none;
      border: none;
      color: var(--muted);
      cursor: pointer;
    }
  }

  .search-section-label {
    font-size: 0.75rem;
    font-weight: 700;
    color: var(--muted);
    padding: 0.5rem 0.85rem 0.25rem;
  }

  .search-msg-results {
    max-height: 180px;
    overflow-y: auto;
    border-bottom: 1px solid var(--border);
  }

  .search-msg-item {
    width: 100%;
    text-align: left;
    padding: 0.5rem 0.85rem;
    background: none;
    border: none;
    border-bottom: 1px solid var(--border);
    color: var(--text);
    cursor: pointer;
    display: flex;
    justify-content: space-between;
    font-size: 0.85rem;
    &:hover { background: var(--surface-hover); }
  }

  .conv-list {
    flex: 1;
    overflow-y: auto;
  }

  .conv-item {
    width: 100%;
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0.8rem 1rem;
    background: none;
    border: none;
    border-bottom: 1px solid var(--border);
    color: var(--text);
    text-align: left;
    cursor: pointer;

    &:hover { background: var(--surface-hover); }
    &.selected { background: rgba(29, 155, 240, 0.1); }
  }

  .conv-avatar {
    width: 42px;
    height: 42px;
    border-radius: 50%;
    background: var(--primary);
    color: #fff;
    display: flex;
    align-items: center;
    justify-content: center;
    font-weight: 700;
    flex-shrink: 0;
    overflow: hidden;

    img {
      width: 100%;
      height: 100%;
      object-fit: cover;
    }
  }

  .conv-meta {
    flex: 1;
    min-width: 0;
  }

  .conv-title-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 0.4rem;
  }

  .conv-title {
    font-weight: 700;
    font-size: 0.92rem;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .conv-time {
    font-size: 0.74rem;
    color: var(--muted);
  }

  .conv-preview {
    font-size: 0.82rem;
    color: var(--muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    margin-top: 0.15rem;
  }

  .chat-pane {
    display: flex;
    flex-direction: column;
    height: 100vh;
    overflow: hidden;
  }

  .empty-chat {
    margin: auto;
    text-align: center;
    padding: 2rem;
    color: var(--muted);
    h3 { margin: 0 0 0.4rem; color: var(--text); }
  }

  .chat-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 0.75rem 1rem;
    border-bottom: 1px solid var(--border);

    .chat-header-left {
      display: flex;
      align-items: center;
      gap: 0.6rem;
      h3 { margin: 0; font-size: 1rem; font-weight: 800; }
      .chat-sub { font-size: 0.78rem; color: var(--muted); }
    }

    .chat-header-actions {
      display: flex;
      gap: 0.45rem;
    }
  }

  .btn-back-mobile {
    display: none;
    background: none;
    border: none;
    color: var(--text);
    font-size: 1.2rem;
    cursor: pointer;
    padding: 0.2rem 0.4rem;
  }

  .messages-scroll {
    flex: 1;
    overflow-y: auto;
    padding: 1rem;
    display: flex;
    flex-direction: column;
    gap: 0.6rem;
  }

  .load-more-wrap {
    text-align: center;
    margin-bottom: 0.5rem;
  }

  .msg-row {
    display: flex;
    justify-content: flex-start;
    &.mine { justify-content: flex-end; }
  }

  .msg-bubble {
    max-width: 72%;
    padding: 0.6rem 0.85rem;
    border-radius: 16px;
    background: var(--surface-hover, rgba(128, 128, 128, 0.15));
    font-size: 0.92rem;

    &.mine {
      background: var(--primary, #1d9bf0);
      color: #fff;
      .msg-time, .btn-unsend { color: rgba(255, 255, 255, 0.85); }
    }

    &.unsent {
      opacity: 0.65;
      font-style: italic;
    }

    &.pending {
      opacity: 0.7;
    }
  }

  .msg-sender {
    font-size: 0.74rem;
    font-weight: 700;
    margin-bottom: 0.2rem;
    opacity: 0.85;
  }

  .msg-media {
    max-width: 100%;
    max-height: 260px;
    border-radius: 10px;
    margin-bottom: 0.35rem;
    display: block;
  }

  .shared-thread-card {
    display: block;
    width: 100%;
    text-align: left;
    padding: 0.55rem 0.7rem;
    border-radius: 10px;
    background: rgba(0, 0, 0, 0.18);
    border: 1px solid rgba(255, 255, 255, 0.18);
    color: inherit;
    margin-bottom: 0.35rem;
    cursor: pointer;
    .st-author { font-size: 0.76rem; font-weight: 700; margin-bottom: 0.2rem; }
    .st-content { font-size: 0.84rem; }
  }

  .shared-thread-unavailable {
    padding: 0.5rem 0.7rem;
    border-radius: 10px;
    background: rgba(0, 0, 0, 0.15);
    font-size: 0.8rem;
    font-style: italic;
    margin-bottom: 0.3rem;
  }

  .msg-text {
    white-space: pre-wrap;
    word-break: break-word;
  }

  .msg-footer {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 0.5rem;
    margin-top: 0.25rem;
    font-size: 0.7rem;
    color: var(--muted);
  }

  .btn-unsend {
    background: none;
    border: none;
    padding: 0;
    font-size: 0.7rem;
    text-decoration: underline;
    cursor: pointer;
    color: inherit;
  }

  .draft-media-bar {
    display: flex;
    justify-content: space-between;
    padding: 0.4rem 1rem;
    background: rgba(29, 155, 240, 0.12);
    font-size: 0.82rem;
    button { background: none; border: none; color: var(--primary); cursor: pointer; font-weight: 700; }
  }

  .composer {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.7rem 1rem;
    border-top: 1px solid var(--border);

    .btn-attach {
      background: none;
      border: 1px solid var(--border);
      border-radius: 50%;
      width: 36px;
      height: 36px;
      cursor: pointer;
      color: var(--text);
    }

    .composer-input {
      flex: 1;
      padding: 0.55rem 0.9rem;
      border-radius: 9999px;
      border: 1px solid var(--border);
      background: transparent;
      color: var(--text);
      font-size: 0.92rem;
    }
  }

  .btn {
    padding: 0.5rem 1rem;
    border-radius: 9999px;
    border: none;
    font-weight: 700;
    cursor: pointer;
    font-size: 0.85rem;
  }
  .btn-sm { padding: 0.35rem 0.8rem; font-size: 0.78rem; }
  .btn-primary { background: var(--primary, #1d9bf0); color: #fff; }
  .btn-outline { background: transparent; border: 1px solid var(--border); color: var(--text); }
  .btn-danger-outline { background: transparent; border: 1px solid #ef4444; color: #ef4444; }
  .hint-text { padding: 1.5rem 1rem; text-align: center; color: var(--muted); font-size: 0.88rem; }
  .alert-error { background: rgba(239, 68, 68, 0.12); color: #ef4444; padding: 0.6rem 1rem; font-size: 0.85rem; }

  .modal-overlay {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.55);
    display: flex;
    align-items: center;
    justify-content: center;
    z-index: 200;
  }
  .modal-card {
    width: 92%;
    max-width: 440px;
    background: var(--bg, #111);
    border: 1px solid var(--border);
    border-radius: 16px;
    padding: 1rem;
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    max-height: 80vh;
  }
  .modal-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    h3 { margin: 0; font-size: 1.05rem; }
    .btn-close { background: none; border: none; color: var(--text); cursor: pointer; font-size: 1rem; }
  }
  .mode-tabs {
    display: flex;
    border-bottom: 1px solid var(--border);
    button {
      flex: 1;
      padding: 0.5rem;
      background: none;
      border: none;
      border-bottom: 2px solid transparent;
      color: var(--muted);
      font-weight: 700;
      cursor: pointer;
      &.active { color: var(--text); border-bottom-color: var(--primary); }
    }
  }
  .modal-input {
    width: 100%;
    padding: 0.55rem 0.8rem;
    border-radius: 10px;
    border: 1px solid var(--border);
    background: transparent;
    color: var(--text);
    box-sizing: border-box;
  }
  .selected-chips {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
    .chip {
      background: rgba(29, 155, 240, 0.18);
      padding: 0.2rem 0.5rem;
      border-radius: 9999px;
      font-size: 0.78rem;
      display: flex;
      align-items: center;
      gap: 0.3rem;
      button { background: none; border: none; color: inherit; cursor: pointer; }
    }
  }
  .user-results {
    overflow-y: auto;
    max-height: 240px;
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
    &.small { max-height: 120px; }
  }
  .user-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0.5rem 0.65rem;
    border-radius: 8px;
    background: none;
    border: 1px solid var(--border);
    color: var(--text);
    cursor: pointer;
    text-align: left;
    &.static { cursor: default; }
    .user-row-info { display: flex; flex-direction: column; font-size: 0.86rem; span { color: var(--muted); font-size: 0.78rem; } }
  }
  .modal-foot { display: flex; justify-content: flex-end; }

  @media (max-width: $mobile) {
    .messages-shell {
      grid-template-columns: 1fr;
    }
    .messages-shell:not(.has-active) .chat-pane {
      display: none;
    }
    .messages-shell.has-active .conv-pane {
      display: none;
    }
    .btn-back-mobile {
      display: inline-block;
    }
  }
</style>
