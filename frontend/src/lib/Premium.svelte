<script lang="ts">
  import { onMount } from 'svelte';
  import { premiumApi, uploadImage, type PaymentHistoryItem, type PremiumStatus } from './api';
  import { loadCurrentUser } from './user';

  let statusData = $state<PremiumStatus | null>(null);
  let payments = $state<PaymentHistoryItem[]>([]);
  let loading = $state(true);
  let errorMsg = $state('');
  let infoMsg = $state('');

  let nationalId = $state('');
  let reason = $state('');
  let facePhotoUrl = $state('');
  let uploadingPhoto = $state(false);
  let submitting = $state(false);
  let checkingOut = $state<string | null>(null);
  let polling = $state(false);

  onMount(() => {
    const params = new URLSearchParams(window.location.search);
    const checkoutResult = params.get('checkout');
    loadAll().then(() => {
      if (checkoutResult === 'success') {
        pollUntilActivated();
      } else if (checkoutResult === 'canceled') {
        infoMsg = 'Payment was canceled. You can choose a plan anytime to activate Premium.';
      }
    });
  });

  async function loadAll() {
    loading = true;
    errorMsg = '';
    try {
      const [st, pay] = await Promise.all([premiumApi.getStatus(), premiumApi.getPayments()]);
      statusData = st;
      payments = pay.payments || [];
    } catch (err: any) {
      errorMsg = err.message || 'Failed to load premium details';
    } finally {
      loading = false;
    }
  }

  async function pollUntilActivated() {
    polling = true;
    infoMsg = 'Confirming your payment with Stripe...';
    for (let i = 0; i < 10; i++) {
      try {
        const st = await premiumApi.getStatus();
        statusData = st;
        if (st.isPremium) {
          infoMsg = 'Your AY.com Premium subscription is now active!';
          await loadCurrentUser();
          const pay = await premiumApi.getPayments();
          payments = pay.payments || [];
          polling = false;
          return;
        }
      } catch {
        break;
      }
      await new Promise((r) => setTimeout(r, 1500));
    }
    polling = false;
    infoMsg = 'Payment received. Activation may take a few moments — please refresh shortly.';
  }

  async function handlePhotoUpload(e: Event) {
    const input = e.target as HTMLInputElement;
    if (!input.files || input.files.length === 0) return;
    uploadingPhoto = true;
    errorMsg = '';
    try {
      facePhotoUrl = await uploadImage(input.files[0], 'profile');
    } catch (err: any) {
      errorMsg = err.message || 'Failed to upload face photo';
    } finally {
      uploadingPhoto = false;
    }
  }

  async function handleSubmitVerification(e: Event) {
    e.preventDefault();
    if (!/^\d{16}$/.test(nationalId.trim())) {
      errorMsg = 'National ID number must be exactly 16 digits.';
      return;
    }
    if (!reason.trim()) {
      errorMsg = 'Please provide a reason for verification.';
      return;
    }
    if (!facePhotoUrl.trim()) {
      errorMsg = 'Please upload a face photo.';
      return;
    }

    submitting = true;
    errorMsg = '';
    infoMsg = '';
    try {
      await premiumApi.submitVerification({
        nationalId: nationalId.trim(),
        reason: reason.trim(),
        facePhotoUrl: facePhotoUrl.trim(),
      });
      nationalId = '';
      reason = '';
      facePhotoUrl = '';
      infoMsg = 'Verification request submitted for admin review.';
      await loadAll();
    } catch (err: any) {
      errorMsg = err.message || 'Failed to submit verification';
    } finally {
      submitting = false;
    }
  }

  async function handleCheckout(plan: 'monthly' | 'yearly') {
    checkingOut = plan;
    errorMsg = '';
    try {
      const res = await premiumApi.checkout(plan);
      if (res.checkoutUrl) {
        window.location.href = res.checkoutUrl;
      }
    } catch (err: any) {
      errorMsg = err.message || 'Failed to start checkout';
      checkingOut = null;
    }
  }

  function formatAmount(cents: number, currency: string): string {
    return `${(cents / 100).toFixed(2)} ${(currency || 'usd').toUpperCase()}`;
  }
</script>

<div class="premium-page">
  <header class="page-header">
    <h1>AY.com Premium</h1>
    <p class="subtitle">Get verified with the blue checkmark and support the platform.</p>
  </header>

  {#if errorMsg}
    <div class="alert alert-error" role="alert">{errorMsg}</div>
  {/if}
  {#if infoMsg}
    <div class="alert alert-info" role="status">{infoMsg}</div>
  {/if}

  <section class="benefits-card">
    <h2>Premium Benefits</h2>
    <ul>
      <li><strong>Verified Blue Checkmark</strong> displayed beside your name across threads, profiles, search, and messages.</li>
      <li><strong>Priority Visibility</strong> in Explore verified filters and community discussions.</li>
      <li><strong>Flexible Plans</strong> with transparent billing and instant renewal extension.</li>
    </ul>
  </section>

  {#if loading}
    <div class="loading-box">Loading your Premium status...</div>
  {:else if statusData}
    <section class="status-card">
      <div class="status-row">
        <span>Identity Verification:</span>
        <strong class="badge badge-{statusData.verificationStatus}">{statusData.verificationStatus}</strong>
      </div>
      <div class="status-row">
        <span>Subscription:</span>
        {#if statusData.isPremium}
          <strong class="badge badge-approved">
            Active ({statusData.plan}) — expires {new Date(statusData.expiresAt).toLocaleDateString()}
          </strong>
        {:else}
          <strong class="badge badge-none">Inactive</strong>
        {/if}
      </div>
    </section>

    {#if statusData.verificationStatus === 'none' || statusData.verificationStatus === 'rejected'}
      <section class="card">
        <h2>Step 1: Identity Verification</h2>
        {#if statusData.verificationStatus === 'rejected'}
          <p class="warn-note">Your previous verification request was rejected. You may submit a new request below.</p>
        {/if}
        <form onsubmit={handleSubmitVerification} class="verify-form">
          <div class="field">
            <label for="nik-input">National ID Number (16 digits)</label>
            <input
              id="nik-input"
              type="text"
              inputmode="numeric"
              maxlength="16"
              placeholder="e.g. 3174012345678901"
              bind:value={nationalId}
              required
            />
          </div>

          <div class="field">
            <label for="reason-input">Reason for Verification</label>
            <textarea
              id="reason-input"
              rows="3"
              placeholder="Tell us why you are requesting verification..."
              bind:value={reason}
              required
            ></textarea>
          </div>

          <div class="field">
            <label for="face-photo-input">Face Photo</label>
            <input id="face-photo-input" type="file" accept="image/*" onchange={handlePhotoUpload} disabled={uploadingPhoto} />
            {#if uploadingPhoto}
              <span class="hint">Uploading photo...</span>
            {:else if facePhotoUrl}
              <img src={facePhotoUrl} alt="Face preview" class="face-preview" />
            {/if}
          </div>

          <button type="submit" class="btn btn-primary" disabled={submitting || uploadingPhoto}>
            {submitting ? 'Submitting...' : 'Submit Verification Request'}
          </button>
        </form>
      </section>
    {:else if statusData.verificationStatus === 'pending'}
      <section class="card">
        <h2>Verification Under Review</h2>
        <p class="hint">Your identity verification request is currently being reviewed by an administrator. You will receive an email once reviewed.</p>
      </section>
    {:else if statusData.verificationStatus === 'approved'}
      <section class="plans-section">
        <h2>{statusData.isPremium ? 'Renew or Extend Plan' : 'Step 2: Choose a Plan'}</h2>
        <div class="plans-grid">
          <div class="plan-card">
            <h3>Monthly</h3>
            <div class="price">$4.99 <span>/ month</span></div>
            <p>30 days of verified blue checkmark and Premium status.</p>
            <button
              type="button"
              class="btn btn-primary"
              disabled={checkingOut !== null || polling}
              onclick={() => handleCheckout('monthly')}
            >
              {checkingOut === 'monthly' ? 'Redirecting...' : statusData.isPremium ? 'Extend 1 Month' : 'Subscribe Monthly'}
            </button>
          </div>

          <div class="plan-card featured">
            <h3>Yearly</h3>
            <div class="price">$49.99 <span>/ year</span></div>
            <p>365 days of verified blue checkmark (save 16%).</p>
            <button
              type="button"
              class="btn btn-primary"
              disabled={checkingOut !== null || polling}
              onclick={() => handleCheckout('yearly')}
            >
              {checkingOut === 'yearly' ? 'Redirecting...' : statusData.isPremium ? 'Extend 1 Year' : 'Subscribe Yearly'}
            </button>
          </div>
        </div>
      </section>
    {/if}

    <section class="card">
      <h2>Payment History</h2>
      {#if payments.length === 0}
        <p class="hint">No payments recorded yet.</p>
      {:else}
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Plan</th>
                <th>Amount</th>
                <th>Status</th>
                <th>Date</th>
              </tr>
            </thead>
            <tbody>
              {#each payments as p (p.id)}
                <tr>
                  <td class="cap">{p.plan}</td>
                  <td>{formatAmount(p.amount_cents, p.currency)}</td>
                  <td><span class="badge badge-{p.status}">{p.status}</span></td>
                  <td>{new Date(p.created_at).toLocaleString()}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </section>
  {/if}
</div>

<style lang="scss">
  .premium-page {
    max-width: 720px;
    margin: 0 auto;
    padding: 1.5rem 1rem 3rem;
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
  }

  .page-header {
    h1 { margin: 0 0 0.25rem; font-size: 1.6rem; font-weight: 800; }
    .subtitle { margin: 0; color: var(--muted); font-size: 0.92rem; }
  }

  .benefits-card, .status-card, .card {
    background: var(--surface, rgba(255, 255, 255, 0.03));
    border: 1px solid var(--border);
    border-radius: 14px;
    padding: 1.15rem;

    h2 { margin: 0 0 0.75rem; font-size: 1.1rem; font-weight: 700; }
    ul { margin: 0; padding-left: 1.2rem; display: flex; flex-direction: column; gap: 0.45rem; font-size: 0.92rem; }
  }

  .status-card {
    display: flex;
    flex-direction: column;
    gap: 0.6rem;
    .status-row { display: flex; justify-content: space-between; align-items: center; font-size: 0.92rem; }
  }

  .badge {
    padding: 0.2rem 0.65rem;
    border-radius: 9999px;
    font-size: 0.78rem;
    font-weight: 700;
    text-transform: capitalize;
    background: rgba(128, 128, 128, 0.2);
    &.badge-approved, &.badge-succeeded { background: rgba(16, 185, 129, 0.18); color: #10b981; }
    &.badge-pending { background: rgba(245, 158, 11, 0.18); color: #f59e0b; }
    &.badge-rejected, &.badge-failed, &.badge-canceled { background: rgba(239, 68, 68, 0.18); color: #ef4444; }
  }

  .verify-form {
    display: flex;
    flex-direction: column;
    gap: 0.9rem;
    .field {
      display: flex;
      flex-direction: column;
      gap: 0.35rem;
      label { font-size: 0.85rem; font-weight: 600; color: var(--muted); }
      input[type="text"], textarea {
        padding: 0.6rem 0.8rem;
        border-radius: 8px;
        border: 1px solid var(--border);
        background: transparent;
        color: var(--text);
        font-size: 0.92rem;
      }
    }
    .face-preview {
      width: 96px;
      height: 96px;
      border-radius: 10px;
      object-fit: cover;
      border: 1px solid var(--border);
    }
  }

  .plans-section h2 { margin: 0 0 0.75rem; font-size: 1.1rem; }
  .plans-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
    gap: 1rem;
  }
  .plan-card {
    border: 1px solid var(--border);
    border-radius: 14px;
    padding: 1.25rem;
    display: flex;
    flex-direction: column;
    gap: 0.65rem;
    &.featured { border-color: var(--primary, #1d9bf0); }
    h3 { margin: 0; font-size: 1.15rem; }
    .price { font-size: 1.65rem; font-weight: 800; span { font-size: 0.85rem; font-weight: 400; color: var(--muted); } }
    p { margin: 0; font-size: 0.88rem; color: var(--muted); flex: 1; }
  }

  .table-wrap { overflow-x: auto; }
  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 0.88rem;
    th, td { padding: 0.6rem 0.5rem; text-align: left; border-bottom: 1px solid var(--border); }
    .cap { text-transform: capitalize; font-weight: 600; }
  }

  .btn {
    padding: 0.6rem 1.2rem;
    border-radius: 9999px;
    border: none;
    font-weight: 700;
    cursor: pointer;
    font-size: 0.9rem;
  }
  .btn-primary { background: var(--primary, #1d9bf0); color: #fff; }
  .btn:disabled { opacity: 0.6; cursor: not-allowed; }
  .alert { padding: 0.75rem 1rem; border-radius: 10px; font-size: 0.9rem; }
  .alert-error { background: rgba(239, 68, 68, 0.14); color: #ef4444; }
  .alert-info { background: rgba(29, 155, 240, 0.14); color: var(--primary, #1d9bf0); }
  .warn-note { color: #f59e0b; font-size: 0.86rem; margin: 0 0 0.75rem; }
  .hint, .loading-box { color: var(--muted); font-size: 0.88rem; }
</style>
