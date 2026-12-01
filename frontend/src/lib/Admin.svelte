<script lang="ts">
  import { onMount } from 'svelte';
  import { adminApi, type AdminUser, type AdminReport, type AdminCategory, type CommunityItem, type CommunityCategory, type PremiumVerificationRequest } from './api';
  import { currentUser } from './user';
  import { navigate } from './router';

  let activeTab = $state<'users' | 'reports' | 'categories' | 'communities' | 'comm-categories' | 'premium' | 'newsletter'>('users');
  let loading = $state(false);
  let errorMsg = $state('');
  let successMsg = $state('');

  let users = $state<AdminUser[]>([]);
  let usersTotal = $state(0);
  let usersPage = $state(1);
  let usersLimit = 20;
  let userSearchQuery = $state('');

  let reports = $state<AdminReport[]>([]);
  let reportsTotal = $state(0);
  let reportsPage = $state(1);
  let reportsLimit = 20;
  let reportStatusFilter = $state('pending');

  let categories = $state<AdminCategory[]>([]);
  let newCategoryName = $state('');
  let editingCategoryId = $state<string | null>(null);
  let editingCategoryName = $state('');

  let banModalUser = $state<AdminUser | null>(null);
  let banModalReason = $state('');
  let reportModalItem = $state<{ report: AdminReport; action: 'accept' | 'reject' } | null>(null);
  let deleteCatModalItem = $state<AdminCategory | null>(null);

  let pendingCommunities = $state<CommunityItem[]>([]);
  let commPage = $state(1);
  let commLimit = 25;
  let commTotal = $state(0);
  let commHasMore = $state(false);

  let commCategories = $state<CommunityCategory[]>([]);
  let newCommCatName = $state('');
  let editingCommCatId = $state<string | null>(null);
  let editingCommCatName = $state('');

  let premiumRequests = $state<PremiumVerificationRequest[]>([]);

  let newsletterSubject = $state('');
  let newsletterBody = $state('');
  let newsletterConfirmOpen = $state(false);
  let sendingNewsletter = $state(false);

  onMount(() => {
    if ($currentUser && !$currentUser.isAdmin) {
      navigate('/home', true);
      return;
    }
    loadCurrentTab();
  });

  function switchTab(tab: 'users' | 'reports' | 'categories' | 'communities' | 'comm-categories' | 'premium' | 'newsletter') {
    activeTab = tab;
    errorMsg = '';
    successMsg = '';
    loadCurrentTab();
  }

  async function confirmSendNewsletter() {
    if (!newsletterSubject.trim() || !newsletterBody.trim() || sendingNewsletter) return;
    sendingNewsletter = true;
    errorMsg = '';
    successMsg = '';
    try {
      const res = await adminApi.sendNewsletter(newsletterSubject.trim(), newsletterBody.trim());
      newsletterConfirmOpen = false;
      newsletterSubject = '';
      newsletterBody = '';
      successMsg = `Newsletter queued for ${res.recipients} active subscriber(s).`;
    } catch (err: any) {
      errorMsg = err.message || 'Failed to send newsletter';
      newsletterConfirmOpen = false;
    } finally {
      sendingNewsletter = false;
    }
  }

  function loadCurrentTab() {
    if (activeTab === 'users') {
      loadUsers();
    } else if (activeTab === 'reports') {
      loadReports();
    } else if (activeTab === 'categories') {
      loadCategories();
    } else if (activeTab === 'communities') {
      loadPendingCommunities();
    } else if (activeTab === 'comm-categories') {
      loadCommunityCategories();
    } else if (activeTab === 'premium') {
      loadPremiumRequests();
    }
  }

  async function loadPremiumRequests() {
    loading = true;
    errorMsg = '';
    try {
      const res = await adminApi.listPremiumRequests('pending', 1, 25);
      premiumRequests = res.requests || [];
    } catch (err: any) {
      errorMsg = err.message || 'Failed to load premium verification requests';
    } finally {
      loading = false;
    }
  }

  async function handleReviewPremium(id: string, action: 'approve' | 'reject') {
    loading = true;
    errorMsg = '';
    successMsg = '';
    try {
      await adminApi.reviewPremiumRequest(id, action);
      successMsg = `Premium verification ${action === 'approve' ? 'approved' : 'rejected'}.`;
      await loadPremiumRequests();
    } catch (err: any) {
      errorMsg = err.message || `Failed to ${action} verification`;
    } finally {
      loading = false;
    }
  }

  async function loadPendingCommunities() {
    loading = true;
    errorMsg = '';
    try {
      const res = await adminApi.listPendingCommunities(commPage, commLimit);
      pendingCommunities = res.communities || [];
      commTotal = res.total;
      commHasMore = res.hasMore;
    } catch (err: any) {
      errorMsg = err.message || 'Failed to load pending communities';
    } finally {
      loading = false;
    }
  }

  async function handleReviewCommunity(id: string, action: 'approve' | 'reject') {
    loading = true;
    errorMsg = '';
    successMsg = '';
    try {
      await adminApi.reviewCommunity(id, action);
      successMsg = `Community ${action === 'approve' ? 'approved' : 'rejected'} successfully.`;
      loadPendingCommunities();
    } catch (err: any) {
      errorMsg = err.message || `Failed to ${action} community`;
    } finally {
      loading = false;
    }
  }

  async function loadCommunityCategories() {
    loading = true;
    errorMsg = '';
    try {
      commCategories = await adminApi.listCommunityCategories();
    } catch (err: any) {
      errorMsg = err.message || 'Failed to load community categories';
    } finally {
      loading = false;
    }
  }

  async function handleCreateCommCat(e: Event) {
    e.preventDefault();
    if (!newCommCatName.trim()) return;
    loading = true;
    try {
      await adminApi.createCommunityCategory(newCommCatName.trim());
      newCommCatName = '';
      loadCommunityCategories();
    } catch (err: any) {
      errorMsg = err.message || 'Failed to create community category';
    } finally {
      loading = false;
    }
  }

  async function saveEditCommCat(cat: CommunityCategory) {
    if (!editingCommCatName.trim()) return;
    loading = true;
    try {
      await adminApi.updateCommunityCategory(cat.id, editingCommCatName.trim());
      editingCommCatId = null;
      loadCommunityCategories();
    } catch (err: any) {
      errorMsg = err.message || 'Failed to update community category';
    } finally {
      loading = false;
    }
  }

  async function handleDeleteCommCat(id: string) {
    if (!confirm('Are you sure you want to delete this community category?')) return;
    loading = true;
    try {
      await adminApi.deleteCommunityCategory(id);
      loadCommunityCategories();
    } catch (err: any) {
      errorMsg = err.message || 'Failed to delete community category';
    } finally {
      loading = false;
    }
  }

  async function loadUsers() {
    loading = true;
    errorMsg = '';
    try {
      const res = await adminApi.getUsers({
        q: userSearchQuery.trim(),
        page: usersPage,
        limit: usersLimit,
      });
      users = res.users;
      usersTotal = res.total;
    } catch (err: any) {
      errorMsg = err.message || 'Failed to load users';
    } finally {
      loading = false;
    }
  }

  async function loadReports() {
    loading = true;
    errorMsg = '';
    try {
      const res = await adminApi.getReports({
        status: reportStatusFilter,
        page: reportsPage,
        limit: reportsLimit,
      });
      reports = res.reports;
      reportsTotal = res.total;
    } catch (err: any) {
      errorMsg = err.message || 'Failed to load reports';
    } finally {
      loading = false;
    }
  }

  async function loadCategories() {
    loading = true;
    errorMsg = '';
    try {
      const res = await adminApi.getCategories();
      categories = res.categories;
    } catch (err: any) {
      errorMsg = err.message || 'Failed to load categories';
    } finally {
      loading = false;
    }
  }

  function handleSearchUsers(e: Event) {
    e.preventDefault();
    usersPage = 1;
    loadUsers();
  }

  async function confirmBanUser() {
    if (!banModalUser) return;
    loading = true;
    errorMsg = '';
    successMsg = '';
    try {
      await adminApi.banUser(banModalUser.id, banModalReason);
      successMsg = `User @${banModalUser.username} has been banned.`;
      banModalUser = null;
      banModalReason = '';
      await loadUsers();
    } catch (err: any) {
      errorMsg = err.message || 'Failed to ban user';
    } finally {
      loading = false;
    }
  }

  async function handleUnbanUser(u: AdminUser) {
    loading = true;
    errorMsg = '';
    successMsg = '';
    try {
      await adminApi.unbanUser(u.id);
      successMsg = `User @${u.username} has been unbanned.`;
      await loadUsers();
    } catch (err: any) {
      errorMsg = err.message || 'Failed to unban user';
    } finally {
      loading = false;
    }
  }

  async function confirmResolveReport() {
    if (!reportModalItem) return;
    loading = true;
    errorMsg = '';
    successMsg = '';
    const { report, action } = reportModalItem;
    try {
      await adminApi.resolveReport(report.id, action);
      successMsg = action === 'accept'
        ? 'Report accepted. Account has been banned and reporter notified.'
        : 'Report rejected/dismissed.';
      reportModalItem = null;
      await loadReports();
    } catch (err: any) {
      errorMsg = err.message || 'Failed to resolve report';
    } finally {
      loading = false;
    }
  }

  async function handleCreateCategory(e: Event) {
    e.preventDefault();
    const name = newCategoryName.trim();
    if (!name) return;
    loading = true;
    errorMsg = '';
    successMsg = '';
    try {
      await adminApi.createCategory(name);
      newCategoryName = '';
      successMsg = `Category "${name}" created.`;
      await loadCategories();
    } catch (err: any) {
      errorMsg = err.message || 'Failed to create category';
    } finally {
      loading = false;
    }
  }

  function startEditCategory(c: AdminCategory) {
    editingCategoryId = c.id;
    editingCategoryName = c.name;
  }

  function cancelEditCategory() {
    editingCategoryId = null;
    editingCategoryName = '';
  }

  async function saveEditCategory(c: AdminCategory) {
    const name = editingCategoryName.trim();
    if (!name || name === c.name) {
      cancelEditCategory();
      return;
    }
    loading = true;
    errorMsg = '';
    successMsg = '';
    try {
      await adminApi.updateCategory(c.id, name);
      cancelEditCategory();
      successMsg = `Category updated to "${name}".`;
      await loadCategories();
    } catch (err: any) {
      errorMsg = err.message || 'Failed to update category';
    } finally {
      loading = false;
    }
  }

  async function confirmDeleteCategory() {
    if (!deleteCatModalItem) return;
    loading = true;
    errorMsg = '';
    successMsg = '';
    try {
      await adminApi.deleteCategory(deleteCatModalItem.id);
      successMsg = `Category "${deleteCatModalItem.name}" deleted.`;
      deleteCatModalItem = null;
      await loadCategories();
    } catch (err: any) {
      errorMsg = err.message || 'Failed to delete category';
    } finally {
      loading = false;
    }
  }
</script>

<div class="admin-page">
  <header class="header">
    <div class="title-row">
      <h2>Admin Panel</h2>
      <span class="badge">Staff</span>
    </div>
    <div class="tabs" role="tablist">
      <button
        class="tab-btn"
        class:active={activeTab === 'users'}
        role="tab"
        aria-selected={activeTab === 'users'}
        onclick={() => switchTab('users')}
      >
        Users
      </button>
      <button
        class="tab-btn"
        class:active={activeTab === 'reports'}
        role="tab"
        aria-selected={activeTab === 'reports'}
        onclick={() => switchTab('reports')}
      >
        Reports
      </button>
      <button
        class="tab-btn"
        class:active={activeTab === 'categories'}
        role="tab"
        aria-selected={activeTab === 'categories'}
        onclick={() => switchTab('categories')}
      >
        Categories
      </button>
      <button
        class="tab-btn"
        class:active={activeTab === 'communities'}
        role="tab"
        aria-selected={activeTab === 'communities'}
        onclick={() => switchTab('communities')}
      >
        Community Requests
      </button>
      <button
        class="tab-btn"
        class:active={activeTab === 'comm-categories'}
        role="tab"
        aria-selected={activeTab === 'comm-categories'}
        onclick={() => switchTab('comm-categories')}
      >
        Community Categories
      </button>
      <button
        class="tab-btn"
        class:active={activeTab === 'premium'}
        role="tab"
        aria-selected={activeTab === 'premium'}
        onclick={() => switchTab('premium')}
      >
        Premium Requests
      </button>
      <button
        class="tab-btn"
        class:active={activeTab === 'newsletter'}
        role="tab"
        aria-selected={activeTab === 'newsletter'}
        onclick={() => switchTab('newsletter')}
      >
        Newsletter
      </button>
    </div>
  </header>

  {#if errorMsg}
    <div class="alert alert-error" role="alert">{errorMsg}</div>
  {/if}
  {#if successMsg}
    <div class="alert alert-success" role="status">{successMsg}</div>
  {/if}

  {#if activeTab === 'users'}
    <div class="tab-panel">
      <form class="search-bar" onsubmit={handleSearchUsers}>
        <input
          type="text"
          placeholder="Search users by name, username, or email..."
          bind:value={userSearchQuery}
        />
        <button type="submit" class="btn btn-primary">Search</button>
      </form>

      {#if loading}
        <div class="loading-state">Loading users...</div>
      {:else if users.length === 0}
        <div class="empty-state">No users found.</div>
      {:else}
        <div class="table-wrap">
          <table class="data-table">
            <thead>
              <tr>
                <th>User</th>
                <th>Email</th>
                <th>Status</th>
                <th>Roles</th>
                <th>Joined</th>
                <th>Action</th>
              </tr>
            </thead>
            <tbody>
              {#each users as u (u.id)}
                <tr>
                  <td class="user-cell">
                    <div class="avatar-ph">
                      {#if u.avatar_url}
                        <img src={u.avatar_url} alt="" />
                      {:else}
                        <span>{u.name ? u.name.charAt(0).toUpperCase() : '?'}</span>
                      {/if}
                    </div>
                    <div>
                      <div class="user-name">{u.name}</div>
                      <div class="user-handle">@{u.username}</div>
                    </div>
                  </td>
                  <td>{u.email}</td>
                  <td>
                    {#if u.is_banned}
                      <span class="status-tag status-banned">Banned</span>
                    {:else if u.is_deactivated}
                      <span class="status-tag status-deactivated">Deactivated</span>
                    {:else if u.is_active}
                      <span class="status-tag status-active">Active</span>
                    {:else}
                      <span class="status-tag status-unverified">Unverified</span>
                    {/if}
                  </td>
                  <td>
                    {#if u.is_admin}
                      <span class="role-tag role-admin">Admin</span>
                    {/if}
                    {#if u.is_verified}
                      <span class="role-tag role-verified">Verified</span>
                    {/if}
                    {#if !u.is_admin && !u.is_verified}
                      <span class="text-muted">User</span>
                    {/if}
                  </td>
                  <td class="text-muted">{u.created_at ? new Date(u.created_at).toLocaleDateString() : ''}</td>
                  <td>
                    {#if u.id === $currentUser?.userId}
                      <span class="text-muted">Current</span>
                    {:else if u.is_admin}
                      <span class="text-muted">Admin</span>
                    {:else if u.is_banned}
                      <button class="btn btn-sm btn-outline" onclick={() => handleUnbanUser(u)}>
                        Unban
                      </button>
                    {:else}
                      <button class="btn btn-sm btn-danger" onclick={() => { banModalUser = u; banModalReason = ''; }}>
                        Ban
                      </button>
                    {/if}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>

        {#if usersTotal > usersLimit}
          <div class="pagination">
            <button
              class="btn btn-sm"
              disabled={usersPage <= 1}
              onclick={() => { usersPage--; loadUsers(); }}
            >
              Previous
            </button>
            <span>Page {usersPage} of {Math.ceil(usersTotal / usersLimit)}</span>
            <button
              class="btn btn-sm"
              disabled={usersPage >= Math.ceil(usersTotal / usersLimit)}
              onclick={() => { usersPage++; loadUsers(); }}
            >
              Next
            </button>
          </div>
        {/if}
      {/if}
    </div>
  {/if}

  {#if activeTab === 'reports'}
    <div class="tab-panel">
      <div class="filter-bar">
        <label for="status-select">Status:</label>
        <select
          id="status-select"
          bind:value={reportStatusFilter}
          onchange={() => { reportsPage = 1; loadReports(); }}
        >
          <option value="pending">Pending</option>
          <option value="accepted">Accepted</option>
          <option value="rejected">Rejected</option>
          <option value="all">All</option>
        </select>
      </div>

      {#if loading}
        <div class="loading-state">Loading reports...</div>
      {:else if reports.length === 0}
        <div class="empty-state">No {reportStatusFilter} reports found.</div>
      {:else}
        <div class="reports-list">
          {#each reports as rep (rep.id)}
            <div class="report-card">
              <div class="report-header">
                <span class="report-reason">Reason: <strong>{rep.reason}</strong></span>
                <span class="status-tag status-{rep.status}">{rep.status}</span>
              </div>
              {#if rep.details}
                <div class="report-details">"{rep.details}"</div>
              {/if}
              <div class="report-meta">
                <div class="report-party">
                  <span class="text-muted">Reported:</span>
                  {#if rep.reported}
                    <a href="/{rep.reported.username}" class="user-link">
                      @{rep.reported.username} ({rep.reported.name})
                    </a>
                  {:else}
                    <span>{rep.reported_id}</span>
                  {/if}
                </div>
                <div class="report-party">
                  <span class="text-muted">Reporter:</span>
                  {#if rep.reporter}
                    <a href="/{rep.reporter.username}" class="user-link">
                      @{rep.reporter.username} ({rep.reporter.name})
                    </a>
                  {:else}
                    <span>{rep.reporter_id}</span>
                  {/if}
                </div>
                <div class="report-date text-muted">
                  {rep.created_at ? new Date(rep.created_at).toLocaleString() : ''}
                </div>
              </div>

              {#if rep.status === 'pending'}
                <div class="report-actions">
                  <button
                    class="btn btn-sm btn-danger"
                    onclick={() => { reportModalItem = { report: rep, action: 'accept' }; }}
                  >
                    Accept & Ban
                  </button>
                  <button
                    class="btn btn-sm btn-outline"
                    onclick={() => { reportModalItem = { report: rep, action: 'reject' }; }}
                  >
                    Reject / Dismiss
                  </button>
                </div>
              {/if}
            </div>
          {/each}
        </div>

        {#if reportsTotal > reportsLimit}
          <div class="pagination">
            <button
              class="btn btn-sm"
              disabled={reportsPage <= 1}
              onclick={() => { reportsPage--; loadReports(); }}
            >
              Previous
            </button>
            <span>Page {reportsPage} of {Math.ceil(reportsTotal / reportsLimit)}</span>
            <button
              class="btn btn-sm"
              disabled={reportsPage >= Math.ceil(reportsTotal / reportsLimit)}
              onclick={() => { reportsPage++; loadReports(); }}
            >
              Next
            </button>
          </div>
        {/if}
      {/if}
    </div>
  {/if}

  {#if activeTab === 'categories'}
    <div class="tab-panel">
      <form class="create-category-form" onsubmit={handleCreateCategory}>
        <input
          type="text"
          placeholder="New category name (e.g. Science, Gaming)..."
          bind:value={newCategoryName}
          maxlength="50"
        />
        <button type="submit" class="btn btn-primary" disabled={!newCategoryName.trim()}>
          Add Category
        </button>
      </form>

      {#if loading}
        <div class="loading-state">Loading categories...</div>
      {:else if categories.length === 0}
        <div class="empty-state">No categories created yet.</div>
      {:else}
        <div class="category-list">
          {#each categories as cat (cat.id)}
            <div class="category-item">
              {#if editingCategoryId === cat.id}
                <div class="cat-edit-row">
                  <input
                    type="text"
                    bind:value={editingCategoryName}
                    class="edit-input"
                  />
                  <button class="btn btn-sm btn-primary" onclick={() => saveEditCategory(cat)}>Save</button>
                  <button class="btn btn-sm btn-outline" onclick={cancelEditCategory}>Cancel</button>
                </div>
              {:else}
                <span class="cat-name">{cat.name}</span>
                <div class="cat-actions">
                  <button class="btn btn-sm btn-outline" onclick={() => startEditCategory(cat)}>
                    Edit
                  </button>
                  <button class="btn btn-sm btn-danger" onclick={() => { deleteCatModalItem = cat; }}>
                    Delete
                  </button>
                </div>
              {/if}
            </div>
          {/each}
        </div>
      {/if}
    </div>
  {/if}

  {#if activeTab === 'communities'}
    <div class="tab-panel">
      {#if loading}
        <div class="loading-state">Loading pending community requests...</div>
      {:else if pendingCommunities.length === 0}
        <div class="empty-state">No pending community requests to review.</div>
      {:else}
        <div class="comm-requests-grid">
          {#each pendingCommunities as comm (comm.id)}
            <div class="comm-request-card">
              <div class="comm-req-header">
                {#if comm.icon_url}
                  <img src={comm.icon_url} alt="" class="comm-req-icon" />
                {:else}
                  <div class="comm-req-icon-ph">{comm.name.charAt(0)}</div>
                {/if}
                <div>
                  <h4>{comm.name}</h4>
                  <span class="text-muted">Creator ID: {comm.creator_id}</span>
                </div>
              </div>
              <p class="comm-req-desc">{comm.description}</p>
              <div class="comm-req-categories">
                {#each (comm.categories || []) as cat}
                  <span class="cat-pill">{cat}</span>
                {/each}
              </div>
              {#if comm.rules && comm.rules.length > 0}
                <div class="comm-req-rules">
                  <strong>Rules:</strong>
                  <ul>
                    {#each comm.rules as r}
                      <li>{r}</li>
                    {/each}
                  </ul>
                </div>
              {/if}
              <div class="comm-req-actions">
                <button class="btn btn-sm btn-primary" onclick={() => handleReviewCommunity(comm.id, 'approve')}>
                  Approve Community
                </button>
                <button class="btn btn-sm btn-danger" onclick={() => handleReviewCommunity(comm.id, 'reject')}>
                  Reject
                </button>
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>
  {/if}

  {#if activeTab === 'comm-categories'}
    <div class="tab-panel">
      <form class="create-category-form" onsubmit={handleCreateCommCat}>
        <input
          type="text"
          placeholder="New community category (e.g. Technology, Gaming)..."
          bind:value={newCommCatName}
          maxlength="50"
        />
        <button type="submit" class="btn btn-primary" disabled={!newCommCatName.trim()}>
          Add Community Category
        </button>
      </form>

      {#if loading}
        <div class="loading-state">Loading community categories...</div>
      {:else if commCategories.length === 0}
        <div class="empty-state">No community categories created yet.</div>
      {:else}
        <div class="category-list">
          {#each commCategories as cat (cat.id)}
            <div class="category-item">
              {#if editingCommCatId === cat.id}
                <div class="cat-edit-row">
                  <input
                    type="text"
                    bind:value={editingCommCatName}
                    class="edit-input"
                  />
                  <button class="btn btn-sm btn-primary" onclick={() => saveEditCommCat(cat)}>Save</button>
                  <button class="btn btn-sm btn-outline" onclick={() => { editingCommCatId = null; }}>Cancel</button>
                </div>
              {:else}
                <span class="cat-name">{cat.name}</span>
                <div class="cat-actions">
                  <button class="btn btn-sm btn-outline" onclick={() => { editingCommCatId = cat.id; editingCommCatName = cat.name; }}>
                    Edit
                  </button>
                  <button class="btn btn-sm btn-danger" onclick={() => handleDeleteCommCat(cat.id)}>
                    Delete
                  </button>
                </div>
              {/if}
            </div>
          {/each}
        </div>
      {/if}
    </div>
  {/if}
  {#if activeTab === 'premium'}
    <div class="tab-panel">
      {#if loading}
        <div class="loading-state">Loading pending premium requests...</div>
      {:else if premiumRequests.length === 0}
        <div class="empty-state">No pending premium verification requests.</div>
      {:else}
        <div class="comm-requests-grid">
          {#each premiumRequests as reqItem (reqItem.id)}
            <div class="comm-request-card">
              <div class="comm-req-header">
                {#if reqItem.facePhotoUrl}
                  <img src={reqItem.facePhotoUrl} alt="Face verification" class="comm-req-icon" />
                {/if}
                <div>
                  <h4>{reqItem.name || 'User'} {#if reqItem.username}(@{reqItem.username}){/if}</h4>
                  <span class="text-muted">Submitted {new Date(reqItem.createdAt).toLocaleString()}</span>
                </div>
              </div>
              <p class="comm-req-desc"><strong>Reason:</strong> {reqItem.reason}</p>
              <div class="comm-req-actions">
                <button class="btn btn-sm btn-primary" onclick={() => handleReviewPremium(reqItem.id, 'approve')}>
                  Approve
                </button>
                <button class="btn btn-sm btn-danger" onclick={() => handleReviewPremium(reqItem.id, 'reject')}>
                  Reject
                </button>
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>
  {:else if activeTab === 'newsletter'}
    <div class="tab-panel">
      <h3>Send Newsletter to Active Subscribers</h3>
      <p class="text-muted">Only active, non-banned, non-deactivated users who opted in to the newsletter will receive this email.</p>
      <form
        class="modal-form"
        onsubmit={(e) => {
          e.preventDefault();
          if (newsletterSubject.trim() && newsletterBody.trim()) {
            newsletterConfirmOpen = true;
          }
        }}
      >
        <label for="nl-subject">Subject</label>
        <input
          id="nl-subject"
          type="text"
          maxlength="200"
          placeholder="Newsletter subject..."
          bind:value={newsletterSubject}
          required
        />
        <label for="nl-body">Body</label>
        <textarea
          id="nl-body"
          rows="8"
          maxlength="10000"
          placeholder="Write your newsletter message..."
          bind:value={newsletterBody}
          required
        ></textarea>
        <button
          type="submit"
          class="btn btn-primary"
          disabled={!newsletterSubject.trim() || !newsletterBody.trim() || sendingNewsletter}
        >
          {sendingNewsletter ? 'Sending...' : 'Review & Send Newsletter'}
        </button>
      </form>
    </div>
  {/if}
</div>

{#if newsletterConfirmOpen}
  <div class="modal-overlay" onclick={() => { newsletterConfirmOpen = false; }}>
    <div class="modal-content" onclick={(e) => e.stopPropagation()}>
      <h3>Confirm Newsletter Broadcast</h3>
      <p>Send newsletter with subject <strong>{newsletterSubject}</strong> to all subscribed active users?</p>
      <div class="modal-actions">
        <button class="btn btn-outline" onclick={() => { newsletterConfirmOpen = false; }}>Cancel</button>
        <button class="btn btn-primary" disabled={sendingNewsletter} onclick={confirmSendNewsletter}>
          {sendingNewsletter ? 'Sending...' : 'Confirm & Send'}
        </button>
      </div>
    </div>
  </div>
{/if}

{#if banModalUser}
  <div class="modal-overlay" onclick={() => { banModalUser = null; }}>
    <div class="modal-content" onclick={(e) => e.stopPropagation()}>
      <h3>Confirm Ban</h3>
      <p>Are you sure you want to ban <strong>@{banModalUser.username}</strong> ({banModalUser.name})?</p>
      <p class="modal-sub">Their active sessions will be terminated and their profile/threads hidden.</p>
      <div class="modal-form">
        <label for="ban-reason">Reason (optional):</label>
        <input id="ban-reason" type="text" placeholder="e.g. Terms violation" bind:value={banModalReason} />
      </div>
      <div class="modal-actions">
        <button class="btn btn-outline" onclick={() => { banModalUser = null; }}>Cancel</button>
        <button class="btn btn-danger" onclick={confirmBanUser}>Yes, Ban Account</button>
      </div>
    </div>
  </div>
{/if}

{#if reportModalItem}
  <div class="modal-overlay" onclick={() => { reportModalItem = null; }}>
    <div class="modal-content" onclick={(e) => e.stopPropagation()}>
      <h3>Confirm Report Resolution</h3>
      {#if reportModalItem.action === 'accept'}
        <p>Accept this report and <strong>BAN</strong> the reported user?</p>
        <p class="modal-sub">The user will be immediately banned and an email update sent to the reporter.</p>
      {:else}
        <p>Reject / dismiss this report without taking action?</p>
      {/if}
      <div class="modal-actions">
        <button class="btn btn-outline" onclick={() => { reportModalItem = null; }}>Cancel</button>
        <button
          class="btn"
          class:btn-danger={reportModalItem.action === 'accept'}
          class:btn-primary={reportModalItem.action === 'reject'}
          onclick={confirmResolveReport}
        >
          Confirm {reportModalItem.action === 'accept' ? 'Accept & Ban' : 'Reject'}
        </button>
      </div>
    </div>
  </div>
{/if}

{#if deleteCatModalItem}
  <div class="modal-overlay" onclick={() => { deleteCatModalItem = null; }}>
    <div class="modal-content" onclick={(e) => e.stopPropagation()}>
      <h3>Delete Category</h3>
      <p>Are you sure you want to delete category <strong>"{deleteCatModalItem.name}"</strong>?</p>
      <p class="modal-sub">This category will be unassigned from existing threads.</p>
      <div class="modal-actions">
        <button class="btn btn-outline" onclick={() => { deleteCatModalItem = null; }}>Cancel</button>
        <button class="btn btn-danger" onclick={confirmDeleteCategory}>Delete</button>
      </div>
    </div>
  </div>
{/if}

<style>
  .admin-page {
    max-width: 900px;
    margin: 0 auto;
    padding: 1.5rem 1rem 3rem;
  }

  .header {
    margin-bottom: 1.5rem;
    border-bottom: 1px solid var(--border-color, #e2e8f0);
    padding-bottom: 1rem;
  }

  .title-row {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    margin-bottom: 1rem;
  }

  .title-row h2 {
    margin: 0;
    font-size: 1.5rem;
    font-weight: 700;
  }

  .badge {
    background: #ef4444;
    color: white;
    font-size: 0.75rem;
    font-weight: 600;
    padding: 0.15rem 0.5rem;
    border-radius: 9999px;
    text-transform: uppercase;
    letter-spacing: 0.05em;
  }

  .tabs {
    display: flex;
    gap: 0.5rem;
  }

  .tab-btn {
    background: transparent;
    border: none;
    padding: 0.5rem 1rem;
    font-size: 0.95rem;
    font-weight: 600;
    color: var(--text-muted, #64748b);
    cursor: pointer;
    border-radius: 0.375rem;
    transition: all 0.15s ease;
  }

  .tab-btn:hover {
    color: var(--text-color, #0f172a);
    background: var(--bg-hover, #f1f5f9);
  }

  .tab-btn.active {
    color: var(--primary-color, #0284c7);
    background: var(--primary-light, #e0f2fe);
  }

  .alert {
    padding: 0.75rem 1rem;
    border-radius: 0.375rem;
    margin-bottom: 1.25rem;
    font-size: 0.9rem;
  }

  .alert-error {
    background: #fef2f2;
    color: #991b1b;
    border: 1px solid #fecaca;
  }

  .alert-success {
    background: #f0fdf4;
    color: #166534;
    border: 1px solid #bbf7d0;
  }

  .search-bar, .create-category-form {
    display: flex;
    gap: 0.5rem;
    margin-bottom: 1.25rem;
  }

  .search-bar input, .create-category-form input {
    flex: 1;
    padding: 0.6rem 0.85rem;
    border: 1px solid var(--border-color, #cbd5e1);
    border-radius: 0.375rem;
    font-size: 0.95rem;
    background: var(--bg-input, #fff);
    color: inherit;
  }

  .filter-bar {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    margin-bottom: 1.25rem;
    font-size: 0.9rem;
  }

  .filter-bar select {
    padding: 0.4rem 0.75rem;
    border: 1px solid var(--border-color, #cbd5e1);
    border-radius: 0.375rem;
    background: var(--bg-input, #fff);
    color: inherit;
  }

  .table-wrap {
    overflow-x: auto;
    border: 1px solid var(--border-color, #e2e8f0);
    border-radius: 0.5rem;
  }

  .data-table {
    width: 100%;
    border-collapse: collapse;
    font-size: 0.9rem;
    text-align: left;
  }

  .data-table th, .data-table td {
    padding: 0.75rem 1rem;
    border-bottom: 1px solid var(--border-color, #e2e8f0);
  }

  .data-table th {
    background: var(--bg-hover, #f8fafc);
    font-weight: 600;
  }

  .user-cell {
    display: flex;
    align-items: center;
    gap: 0.6rem;
  }

  .avatar-ph {
    width: 34px;
    height: 34px;
    border-radius: 50%;
    background: #cbd5e1;
    display: flex;
    align-items: center;
    justify-content: center;
    overflow: hidden;
    font-weight: bold;
    flex-shrink: 0;
  }

  .avatar-ph img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  .user-name {
    font-weight: 600;
  }

  .user-handle {
    font-size: 0.8rem;
    color: var(--text-muted, #64748b);
  }

  .status-tag, .role-tag {
    display: inline-block;
    padding: 0.15rem 0.45rem;
    border-radius: 0.25rem;
    font-size: 0.75rem;
    font-weight: 600;
  }

  .status-active { background: #dcfce7; color: #15803d; }
  .status-banned { background: #fee2e2; color: #b91c1c; }
  .status-deactivated { background: #f1f5f9; color: #64748b; }
  .status-unverified { background: #fef3c7; color: #b45309; }
  .status-pending { background: #fef3c7; color: #b45309; }
  .status-accepted { background: #fee2e2; color: #b91c1c; }
  .status-rejected { background: #f1f5f9; color: #64748b; }

  .role-admin { background: #fce7f3; color: #be185d; margin-right: 0.25rem; }
  .role-verified { background: #e0f2fe; color: #0369a1; }

  .reports-list {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  .report-card {
    border: 1px solid var(--border-color, #e2e8f0);
    border-radius: 0.5rem;
    padding: 1rem;
    background: var(--bg-card, #fff);
  }

  .report-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 0.5rem;
  }

  .report-details {
    background: var(--bg-hover, #f8fafc);
    padding: 0.5rem 0.75rem;
    border-radius: 0.375rem;
    font-style: italic;
    margin-bottom: 0.75rem;
  }

  .report-meta {
    display: flex;
    flex-wrap: wrap;
    gap: 1rem;
    font-size: 0.85rem;
    margin-bottom: 0.75rem;
  }

  .user-link {
    color: var(--primary-color, #0284c7);
    text-decoration: none;
    font-weight: 500;
  }

  .user-link:hover {
    text-decoration: underline;
  }

  .report-actions {
    display: flex;
    gap: 0.5rem;
  }

  .category-list {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .category-item {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0.75rem 1rem;
    border: 1px solid var(--border-color, #e2e8f0);
    border-radius: 0.375rem;
    background: var(--bg-card, #fff);
  }

  .cat-edit-row {
    display: flex;
    gap: 0.5rem;
    width: 100%;
  }

  .cat-edit-row input {
    flex: 1;
    padding: 0.4rem 0.6rem;
    border: 1px solid var(--border-color, #cbd5e1);
    border-radius: 0.25rem;
  }

  .cat-name {
    font-weight: 600;
  }

  .cat-actions {
    display: flex;
    gap: 0.5rem;
  }

  .pagination {
    display: flex;
    justify-content: center;
    align-items: center;
    gap: 1rem;
    margin-top: 1.25rem;
    font-size: 0.9rem;
  }

  .loading-state, .empty-state {
    text-align: center;
    padding: 2.5rem 1rem;
    color: var(--text-muted, #64748b);
  }

  .text-muted {
    color: var(--text-muted, #64748b);
  }

  .btn {
    padding: 0.5rem 1rem;
    border-radius: 0.375rem;
    font-weight: 600;
    font-size: 0.9rem;
    cursor: pointer;
    border: none;
    transition: opacity 0.15s ease;
  }

  .btn:hover:not(:disabled) {
    opacity: 0.9;
  }

  .btn:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .btn-sm {
    padding: 0.3rem 0.65rem;
    font-size: 0.8rem;
  }

  .btn-primary {
    background: var(--primary-color, #0284c7);
    color: #fff;
  }

  .btn-danger {
    background: #ef4444;
    color: #fff;
  }

  .btn-outline {
    background: transparent;
    border: 1px solid var(--border-color, #cbd5e1);
    color: inherit;
  }

  .modal-overlay {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.5);
    display: flex;
    align-items: center;
    justify-content: center;
    z-index: 1000;
  }

  .modal-content {
    background: var(--bg-card, #fff);
    border-radius: 0.5rem;
    max-width: 450px;
    width: 90%;
    padding: 1.5rem;
    box-shadow: 0 10px 25px rgba(0, 0, 0, 0.2);
  }

  .modal-content h3 {
    margin-top: 0;
    margin-bottom: 0.75rem;
  }

  .modal-sub {
    font-size: 0.85rem;
    color: var(--text-muted, #64748b);
    margin-bottom: 1rem;
  }

  .modal-form {
    margin-bottom: 1.25rem;
  }

  .modal-form label {
    display: block;
    font-size: 0.85rem;
    font-weight: 600;
    margin-bottom: 0.35rem;
  }

  .modal-form input {
    width: 100%;
    padding: 0.5rem;
    border: 1px solid var(--border-color, #cbd5e1);
    border-radius: 0.375rem;
    box-sizing: border-box;
  }

  .modal-actions {
    display: flex;
    justify-content: flex-end;
    gap: 0.5rem;
  }
</style>
