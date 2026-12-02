<script lang="ts">
  import { onMount } from 'svelte';
  import { communityApi, uploadImage, type CommunityCategory } from './api';
  import { navigate } from './router';

  let name = $state('');
  let description = $state('');
  let iconUrl = $state('');
  let bannerUrl = $state('');
  let selectedCategoryIds = $state<string[]>([]);
  let rules = $state<string[]>(['Be respectful to all members']);
  let newRule = $state('');

  let categories = $state<CommunityCategory[]>([]);
  let loadingCategories = $state(false);
  let submitting = $state(false);
  let uploadingIcon = $state(false);
  let uploadingBanner = $state(false);
  let errorMsg = $state('');
  let successMsg = $state('');

  onMount(async () => {
    loadingCategories = true;
    try {
      categories = await communityApi.listCategories();
    } catch {
      categories = [];
    } finally {
      loadingCategories = false;
    }
  });

  function toggleCategory(catId: string) {
    if (selectedCategoryIds.includes(catId)) {
      selectedCategoryIds = selectedCategoryIds.filter((id) => id !== catId);
    } else {
      selectedCategoryIds = [...selectedCategoryIds, catId];
    }
  }

  function addRule() {
    if (newRule.trim()) {
      rules = [...rules, newRule.trim()];
      newRule = '';
    }
  }

  function removeRule(index: number) {
    rules = rules.filter((_, i) => i !== index);
  }

  async function handleIconUpload(e: Event) {
    const target = e.target as HTMLInputElement;
    if (!target.files || target.files.length === 0) return;
    uploadingIcon = true;
    errorMsg = '';
    try {
      iconUrl = await uploadImage(target.files[0], 'profile');
    } catch (err: any) {
      errorMsg = err.message || 'Failed to upload icon';
    } finally {
      uploadingIcon = false;
    }
  }

  async function handleBannerUpload(e: Event) {
    const target = e.target as HTMLInputElement;
    if (!target.files || target.files.length === 0) return;
    uploadingBanner = true;
    errorMsg = '';
    try {
      bannerUrl = await uploadImage(target.files[0], 'banner');
    } catch (err: any) {
      errorMsg = err.message || 'Failed to upload banner';
    } finally {
      uploadingBanner = false;
    }
  }

  async function handleSubmit(e: Event) {
    e.preventDefault();
    if (!name.trim() || !description.trim()) {
      errorMsg = 'Name and description are required.';
      return;
    }
    if (!iconUrl.trim() || !bannerUrl.trim()) {
      errorMsg = 'Icon and banner are required.';
      return;
    }
    if (selectedCategoryIds.length === 0) {
      errorMsg = 'Please select at least one category.';
      return;
    }
    if (rules.length === 0) {
      errorMsg = 'Please provide at least one community rule.';
      return;
    }

    submitting = true;
    errorMsg = '';
    try {
      const selectedNames = categories
        .filter((c) => selectedCategoryIds.includes(c.id))
        .map((c) => c.name);
      await communityApi.create({
        name: name.trim(),
        description: description.trim(),
        iconUrl: iconUrl.trim(),
        bannerUrl: bannerUrl.trim(),
        categoryIds: selectedNames,
        rules,
      });
      successMsg = 'Community request submitted! An administrator will review your community shortly.';
      setTimeout(() => {
        navigate('/communities');
      }, 1500);
    } catch (err: any) {
      errorMsg = err.message || 'Failed to create community';
    } finally {
      submitting = false;
    }
  }
</script>

<div class="create-community-page">
  <div class="form-card">
    <div class="header">
      <button class="btn-back" onclick={() => navigate('/communities')}>← Back</button>
      <h2>Create a Community</h2>
    </div>

    {#if errorMsg}
      <div class="alert alert-error">{errorMsg}</div>
    {/if}
    {#if successMsg}
      <div class="alert alert-success">{successMsg}</div>
    {/if}

    <form onsubmit={handleSubmit}>
      <div class="banner-upload-area" style="background-image: url('{bannerUrl || ''}')">
        <label class="upload-btn-label">
          {uploadingBanner ? 'Uploading...' : 'Upload Banner'}
          <input type="file" accept="image/*" onchange={handleBannerUpload} disabled={uploadingBanner} />
        </label>
        <div class="icon-upload-area">
          {#if iconUrl}
            <img src={iconUrl} alt="Community Icon" class="icon-img" />
          {:else}
            <div class="icon-placeholder">Icon</div>
          {/if}
          <label class="icon-upload-btn" aria-label="Upload community icon">
            {#if uploadingIcon}
              ...
            {:else}
              <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <path d="M23 19a2 2 0 0 1-2 2H3a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h4l2-3h6l2 3h4a2 2 0 0 1 2 2z" />
                <circle cx="12" cy="13" r="4" />
              </svg>
            {/if}
            <input type="file" accept="image/*" onchange={handleIconUpload} disabled={uploadingIcon} />
          </label>
        </div>
      </div>

      <div class="form-group">
        <label for="comm-name">Community Name *</label>
        <input
          id="comm-name"
          type="text"
          placeholder="e.g. Go Developers Indonesia"
          bind:value={name}
          maxlength="100"
          required
        />
      </div>

      <div class="form-group">
        <label for="comm-desc">Description *</label>
        <textarea
          id="comm-desc"
          rows="3"
          placeholder="Describe your community purpose, topic, and who should join..."
          bind:value={description}
          required
        ></textarea>
      </div>

      <div class="form-group">
        <label>Categories * (Select at least one)</label>
        <div class="categories-selector">
          {#each categories as cat}
            <button
              type="button"
              class="cat-chip"
              class:selected={selectedCategoryIds.includes(cat.id)}
              onclick={() => toggleCategory(cat.id)}
            >
              {cat.name}
            </button>
          {/each}
        </div>
      </div>

      <div class="form-group">
        <label>Community Rules *</label>
        <div class="rules-builder">
          <div class="rule-input-row">
            <input
              type="text"
              placeholder="Add a rule (e.g. No spam or self-promotion)"
              bind:value={newRule}
              onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); addRule(); } }}
            />
            <button type="button" class="btn btn-outline btn-sm" onclick={addRule}>Add</button>
          </div>
          <ul class="rules-list">
            {#each rules as r, index}
              <li>
                <span>{index + 1}. {r}</span>
                <button type="button" class="btn-del" onclick={() => removeRule(index)}>✕</button>
              </li>
            {/each}
          </ul>
        </div>
      </div>

      <div class="actions">
        <button type="button" class="btn btn-outline" onclick={() => navigate('/communities')}>Cancel</button>
        <button type="submit" class="btn btn-primary" disabled={submitting || uploadingIcon || uploadingBanner}>
          {submitting ? 'Submitting...' : 'Submit for Review'}
        </button>
      </div>
    </form>
  </div>
</div>

<style>
  .create-community-page {
    max-width: 640px;
    margin: 0 auto;
    padding: 24px 16px;
  }
  .form-card {
    background: var(--bg-card, rgba(255, 255, 255, 0.04));
    border: 1px solid var(--border-color, #2f3336);
    border-radius: 16px;
    padding: 24px;
  }
  .header {
    display: flex;
    align-items: center;
    gap: 16px;
    margin-bottom: 24px;
  }
  .header h2 {
    margin: 0;
    font-size: 20px;
    font-weight: 800;
  }
  .btn-back {
    background: none;
    border: none;
    color: var(--primary, #1d9bf0);
    font-weight: 600;
    cursor: pointer;
    font-size: 14px;
  }
  .banner-upload-area {
    height: 120px;
    border-radius: 12px;
    background-color: rgba(128, 128, 128, 0.16);
    border: 1px solid var(--border);
    background-size: cover;
    background-position: center;
    position: relative;
    margin-bottom: 36px;
    display: flex;
    justify-content: flex-end;
    align-items: flex-start;
    padding: 12px;
  }
  .upload-btn-label {
    background: rgba(15, 20, 25, 0.75);
    color: #fff;
    padding: 6px 12px;
    border-radius: 9999px;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }
  .upload-btn-label input, .icon-upload-btn input {
    display: none;
  }
  .icon-upload-area {
    position: absolute;
    bottom: -24px;
    left: 20px;
    width: 64px;
    height: 64px;
  }
  .icon-img {
    width: 100%;
    height: 100%;
    border-radius: 14px;
    border: 3px solid var(--bg);
    object-fit: cover;
    background: var(--bg);
  }
  .icon-placeholder {
    width: 100%;
    height: 100%;
    border-radius: 14px;
    border: 3px solid var(--bg);
    background: rgba(128, 128, 128, 0.28);
    display: flex;
    align-items: center;
    justify-content: center;
    font-size: 11px;
    font-weight: 600;
    color: var(--text);
  }
  .icon-upload-btn {
    position: absolute;
    right: -4px;
    bottom: -4px;
    background: var(--primary, #1d9bf0);
    color: #fff;
    width: 24px;
    height: 24px;
    border-radius: 50%;
    display: flex;
    align-items: center;
    justify-content: center;
    font-size: 12px;
    cursor: pointer;
  }
  .form-group {
    margin-bottom: 20px;
  }
  .form-group label {
    display: block;
    margin-bottom: 6px;
    font-size: 13px;
    font-weight: 600;
    color: var(--text-muted, #71767b);
  }
  .form-group input[type="text"], .form-group textarea {
    width: 100%;
    background: rgba(128, 128, 128, 0.1);
    border: 1px solid var(--border);
    color: var(--text);
    font-family: inherit;
    line-height: 1.5;
    padding: 10px 14px;
    border-radius: 10px;
    font-size: 14px;
    box-sizing: border-box;
    outline: none;
    transition: border-color 0.15s ease, background-color 0.15s ease;
  }
  .form-group input[type="text"]:focus, .form-group textarea:focus {
    border-color: var(--primary, #1d9bf0);
    background: var(--bg);
  }
  .form-group textarea {
    resize: vertical;
  }
  .categories-selector {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .cat-chip {
    background: none;
    border: 1px solid var(--border);
    color: var(--text);
    padding: 6px 14px;
    border-radius: 9999px;
    font-size: 13px;
    cursor: pointer;
  }
  .cat-chip.selected {
    background: var(--primary, #1d9bf0);
    color: #fff;
    border-color: var(--primary, #1d9bf0);
  }
  .rules-builder {
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 12px;
    background: rgba(128, 128, 128, 0.06);
  }
  .rule-input-row {
    display: flex;
    gap: 8px;
    margin-bottom: 12px;
  }
  .rules-list {
    list-style: none;
    padding: 0;
    margin: 0;
  }
  .rules-list li {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 6px 8px;
    border-bottom: 1px solid var(--border);
    font-size: 13px;
  }
  .btn-del {
    background: none;
    border: none;
    color: #f4212e;
    cursor: pointer;
    font-size: 14px;
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 12px;
    margin-top: 24px;
  }
  .btn {
    padding: 10px 20px;
    border-radius: 9999px;
    font-weight: 700;
    font-size: 14px;
    cursor: pointer;
    border: none;
  }
  .btn-primary {
    background: var(--primary, #1d9bf0);
    color: #fff;
  }
  .btn-outline {
    background: transparent;
    border: 1px solid var(--border);
    color: var(--text);
  }
  .btn-sm {
    padding: 6px 14px;
    font-size: 12px;
  }
  .alert {
    padding: 12px 16px;
    border-radius: 8px;
    margin-bottom: 16px;
    font-size: 13px;
  }
  .alert-error {
    background: rgba(244, 33, 46, 0.1);
    color: #f4212e;
    border: 1px solid #f4212e;
  }
  .alert-success {
    background: rgba(0, 186, 124, 0.1);
    color: #00ba7c;
    border: 1px solid #00ba7c;
  }
</style>
