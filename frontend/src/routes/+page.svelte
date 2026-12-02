<script lang="ts">
  import { onMount } from 'svelte';
  import { env } from '$env/dynamic/public';

  const apiURL = env.PUBLIC_API_URL || 'http://localhost:8080';
  let email = '';
  let password = '';
  let message = '';
  let messageKind = 'error';
  let user = null;
  let users = [];
  let loading = true;
  let savingProfile = false;
  let creatingUser = false;
  let office = '';
  let station = '';
  let contactInformation = '';
  let newName = '';
  let newEmail = '';
  let newPassword = '';
  let newRole = 'officer';
  let newOffice = '';
  let newStation = '';
  let newContactInformation = '';
  let newSupervisorID = '';
  let travelDescription = '';
  let travelEntries = [];
  let tripGroups = [];
  let travelDraft = null;
  let submittingTravel = false;
  let savingTravel = false;
  let travelRequestID = '';
  let selectedTripGroupID = '';
  let newTripGroupDescription = '';
  let creatingTripGroup = false;

  onMount(async () => {
    try {
      const response = await fetch(`${apiURL}/api/auth/me`, { credentials: 'include' });
      if (response.ok) {
        const data = await response.json();
        setUser(data.user);
        await loadUsers();
        await loadTripGroups();
        await loadTravelEntries();
      }
    } catch {
      messageKind = 'error';
      message = 'Could not connect to the application server.';
    } finally {
      loading = false;
    }
  });

  function setUser(value) {
    user = value;
    office = value.office || '';
    station = value.station || '';
    contactInformation = value.contactInformation || '';
  }

  async function request(path, init = {}) {
    const response = await fetch(`${apiURL}${path}`, {
      ...init,
      credentials: 'include',
      headers: { 'Content-Type': 'application/json', ...init.headers }
    });
    const data = await response.json();
    if (!response.ok) throw new Error(data.error || 'The request could not be completed.');
    return data;
  }

  async function login() {
    message = '';
    try {
      const data = await request('/api/auth/login', {
        method: 'POST',
        body: JSON.stringify({ email, password })
      });
      setUser(data.user);
      password = '';
      await loadUsers();
      await loadTripGroups();
      await loadTravelEntries();
      messageKind = 'success';
      message = `Signed in as ${data.user.fullName}.`;
    } catch (error) {
      messageKind = 'error';
      message = error instanceof Error ? error.message : 'Unable to sign in.';
    }
  }

  async function loadUsers() {
    if (user?.role !== 'administrator') return;
    try {
      const data = await request('/api/users');
      users = data.users;
    } catch (error) {
      messageKind = 'error';
      message = error instanceof Error ? error.message : 'Could not load users.';
    }
  }

  async function loadTravelEntries() {
    try {
      const data = await request('/api/travel/entries');
      travelEntries = data.entries;
    } catch (error) {
      messageKind = 'error';
      message = error instanceof Error ? error.message : 'Could not load travel entries.';
    }
  }

  async function loadTripGroups() {
    try {
      const data = await request('/api/travel/groups');
      tripGroups = data.groups;
    } catch (error) {
      messageKind = 'error';
      message = error instanceof Error ? error.message : 'Could not load trip groups.';
    }
  }

  async function createTripGroup() {
    creatingTripGroup = true;
    message = '';
    try {
      const data = await request('/api/travel/groups', {
        method: 'POST',
        body: JSON.stringify({ description: newTripGroupDescription })
      });
      newTripGroupDescription = '';
      await loadTripGroups();
      selectedTripGroupID = data.group.id;
      messageKind = 'success';
      message = `Trip group "${data.group.description}" created. Log each travel day separately and select this group.`;
    } catch (error) {
      messageKind = 'error';
      message = error instanceof Error ? error.message : 'Could not create trip group.';
    } finally {
      creatingTripGroup = false;
    }
  }

  async function createTravelDraft() {
    if (!travelRequestID) travelRequestID = crypto.randomUUID();
    submittingTravel = true;
    message = '';
    try {
      const data = await request('/api/travel/entries', {
        method: 'POST',
        body: JSON.stringify({
          requestId: travelRequestID,
          description: travelDescription,
          tripGroupId: selectedTripGroupID || null
        })
      });
      travelDraft = data.entry;
      travelRequestID = crypto.randomUUID();
      travelDescription = '';
      messageKind = 'success';
      message = data.entry.missingFields.length
        ? 'Draft started. Please fill in or correct the highlighted travel details.'
        : 'Draft interpreted. Review the details before recording it.';
      await loadTripGroups();
      await loadTravelEntries();
    } catch (error) {
      messageKind = 'error';
      message = error instanceof Error ? error.message : 'Could not start a travel draft.';
    } finally {
      submittingTravel = false;
    }
  }

  function travelPayload(entry) {
    return {
      travelDate: entry.travelDate || '',
      returnDate: entry.returnDate || '',
      departureTime: entry.departureTime || '',
      returnTime: entry.returnTime || '',
      departureStation: entry.departureStation || '',
      destination: entry.destination || '',
      route: entry.route || '',
      natureOfDuties: entry.natureOfDuties || '',
      transportation: entry.transportation || '',
      milesTravelled: entry.milesTravelled ?? null,
      tripGroupId: entry.tripGroupId || null
    };
  }

  async function saveTravelDraft() {
    if (!travelDraft) return false;
    savingTravel = true;
    message = '';
    try {
      const data = await request(`/api/travel/entries/${travelDraft.id}`, {
        method: 'PATCH',
        body: JSON.stringify(travelPayload(travelDraft))
      });
      travelDraft = data.entry;
      await loadTripGroups();
      await loadTravelEntries();
      messageKind = data.entry.missingFields.length ? 'error' : 'success';
      message = data.entry.missingFields.length
        ? 'Saved as a draft. Complete the required details before confirming.'
        : 'Draft saved. Review the details, then confirm to record it.';
      return true;
    } catch (error) {
      messageKind = 'error';
      message = error instanceof Error ? error.message : 'Could not save travel draft.';
      return false;
    } finally {
      savingTravel = false;
    }
  }

  async function confirmTravelEntry() {
    if (!travelDraft || !(await saveTravelDraft())) return;
    if (travelDraft.missingFields.length) return;
    savingTravel = true;
    try {
      const data = await request(`/api/travel/entries/${travelDraft.id}/confirm`, { method: 'POST' });
      travelDraft = null;
      messageKind = 'success';
      message = data.alreadyConfirmed ? 'This travel entry was already recorded.' : 'Travel entry recorded.';
      await loadTravelEntries();
    } catch (error) {
      messageKind = 'error';
      message = error instanceof Error ? error.message : 'Could not confirm travel entry.';
    } finally {
      savingTravel = false;
    }
  }

  function editTravelEntry(entry) {
    travelDraft = { ...entry };
    selectedTripGroupID = entry.tripGroupId || '';
    message = '';
  }

  function tripGroupName(groupID) {
    return tripGroups.find((group) => group.id === groupID)?.description || '';
  }

  function fieldLabel(field) {
    const labels = {
      travelDate: 'Travel date',
      departureTime: 'Departure time',
      returnTime: 'Return time',
      departureStation: 'Departure station',
      destination: 'Destination',
      natureOfDuties: 'Nature of official duties',
      returnDate: 'Return date (needed for overnight travel)'
    };
    return labels[field] || field;
  }

  async function saveProfile() {
    savingProfile = true;
    message = '';
    try {
      const data = await request('/api/me/profile', {
        method: 'PUT',
        body: JSON.stringify({ office, station, contactInformation })
      });
      setUser(data.profile);
      messageKind = 'success';
      message = 'Your profile was saved.';
    } catch (error) {
      messageKind = 'error';
      message = error instanceof Error ? error.message : 'Could not save your profile.';
    } finally {
      savingProfile = false;
    }
  }

  async function createUser() {
    creatingUser = true;
    message = '';
    try {
      const registeredEmail = newEmail.trim();
      await request('/api/users', {
        method: 'POST',
        body: JSON.stringify({
          fullName: newName,
          email: newEmail,
          password: newPassword,
          role: newRole,
          office: newOffice,
          station: newStation,
          contactInformation: newContactInformation,
          supervisorId: newRole === 'officer' ? newSupervisorID || null : null
        })
      });
      newName = '';
      newEmail = '';
      newPassword = '';
      newOffice = '';
      newStation = '';
      newContactInformation = '';
      newSupervisorID = '';
      await loadUsers();
      messageKind = 'success';
      message = `Account created for ${registeredEmail}. Share the temporary password securely.`;
    } catch (error) {
      messageKind = 'error';
      message = error instanceof Error ? error.message : 'Could not create the account.';
    } finally {
      creatingUser = false;
    }
  }

  async function logout() {
    try {
      await request('/api/auth/logout', { method: 'POST' });
      user = null;
      users = [];
      tripGroups = [];
      travelEntries = [];
      travelDraft = null;
      selectedTripGroupID = '';
      message = 'You have signed out.';
      messageKind = 'success';
    } catch (error) {
      messageKind = 'error';
      message = error instanceof Error ? error.message : 'Could not sign out.';
    }
  }
</script>

<svelte:head>
  <title>Subsistence Assistant</title>
  <meta name="description" content="Departmental subsistence claim management" />
</svelte:head>

<main>
  <header class="topbar">
    <div>
      <div class="eyebrow">Science &amp; Technology Unit</div>
      <h1>Subsistence Assistant</h1>
    </div>
    {#if user}
      <button class="secondary" on:click={logout}>Sign out</button>
    {/if}
  </header>

  {#if message}
    <p class:success={messageKind === 'success'} class:error={messageKind === 'error'} role="status">{message}</p>
  {/if}

  {#if loading}
    <section class="card"><p>Checking your sign-in…</p></section>
  {:else if user}
    <section class="welcome card">
      <div>
        <p class="eyebrow">Signed in</p>
        <h2>Welcome, {user.fullName}</h2>
        <span class="role">{user.role}</span>
      </div>
      <p class="muted">Describe official travel in your own words. Review the parsed details, correct anything needed, and confirm before it is recorded.</p>
    </section>

    <section class="card travel-card">
      <h2>Log daily travel</h2>
      <p class="muted">Log one daily record at a time. For a multi-day trip, create a trip group and select it for each day's entry. Dates and times are prefilled when recognized; review and confirm every daily record separately. This version does not use AI.</p>
      <form on:submit|preventDefault={createTravelDraft}>
        <label>Trip group
          <select bind:value={selectedTripGroupID}>
            <option value="">Independent trip (no group)</option>
            {#each tripGroups as group (group.id)}
              <option value={group.id}>{group.description}{group.startDate ? ` · ${group.startDate}${group.endDate && group.endDate !== group.startDate ? ` – ${group.endDate}` : ''}` : ''}</option>
            {/each}
          </select>
        </label>
        {#if tripGroups.length === 0}
          <p class="muted small">No trip groups yet. Create one below to connect related daily travel entries.</p>
        {/if}
        <label for="travel-description">What travel are you recording?</label>
        <textarea id="travel-description" bind:value={travelDescription} on:input={() => (travelRequestID = '')} rows="4" maxlength="5000" placeholder="I travelled to Belize City yesterday from 8 AM until 8 PM for an education technology meeting." required></textarea>
        <button type="submit" disabled={submittingTravel}>{submittingTravel ? 'Starting draft…' : 'Review travel details'}</button>
      </form>
      <details class="new-group" open={tripGroups.length === 0}>
        <summary>Create a trip group for related travel days</summary>
        <p class="muted small">A trip group keeps related daily records together. Create it once, then select it when logging each day of the trip.</p>
        <form on:submit|preventDefault={createTripGroup}>
          <label for="trip-group-description">Trip name or purpose</label>
          <input id="trip-group-description" bind:value={newTripGroupDescription} maxlength="160" placeholder="Belize City education technology meetings" required />
          <button type="submit" class="secondary" disabled={creatingTripGroup}>{creatingTripGroup ? 'Creating…' : 'Create trip group'}</button>
        </form>
      </details>
    </section>

    {#if travelDraft}
      <section class="card travel-editor">
        <div class="section-heading">
          <div>
            <p class="eyebrow">{travelDraft.status === 'recorded' ? 'Correcting a recorded entry' : 'Travel preview'}</p>
            <h2>Review travel details</h2>
          </div>
          <button class="secondary" type="button" on:click={() => (travelDraft = null)}>Close</button>
        </div>
        {#if travelDraft.sourceText}
          <blockquote>{travelDraft.sourceText}</blockquote>
        {/if}
        {#if travelDraft.missingFields?.length}
          <p class="clarification"><strong>Needs clarification:</strong> {travelDraft.missingFields.map(fieldLabel).join(', ')}</p>
        {/if}
        {#if travelDraft.potentialDuplicate}
          <p class="clarification"><strong>Possible duplicate:</strong> There is already an entry with the same date, destination, and times. Review your history; multiple legitimate trips on one day are allowed.</p>
        {/if}
        <div class="travel-fields">
          <label>Travel date<input type="date" bind:value={travelDraft.travelDate} class:needs-input={travelDraft.missingFields?.includes('travelDate')} /></label>
          <label>Departure time<input type="time" bind:value={travelDraft.departureTime} class:needs-input={travelDraft.missingFields?.includes('departureTime')} /></label>
          <label>Return time<input type="time" bind:value={travelDraft.returnTime} class:needs-input={travelDraft.missingFields?.includes('returnTime')} /></label>
          <label>Return date <span class="optional">(leave blank for same-day travel)</span><input type="date" bind:value={travelDraft.returnDate} class:needs-input={travelDraft.missingFields?.includes('returnDate')} /></label>
          <label>Departure station<input bind:value={travelDraft.departureStation} class:needs-input={travelDraft.missingFields?.includes('departureStation')} /></label>
          <label>Destination<input bind:value={travelDraft.destination} class:needs-input={travelDraft.missingFields?.includes('destination')} /></label>
          <label>Route <span class="optional">(optional)</span><input bind:value={travelDraft.route} /></label>
          <label>Nature of official duties<textarea bind:value={travelDraft.natureOfDuties} rows="2" class:needs-input={travelDraft.missingFields?.includes('natureOfDuties')}></textarea></label>
          <label>Transportation <span class="optional">(optional)</span><input bind:value={travelDraft.transportation} /></label>
          <label>Miles travelled <span class="optional">(optional)</span><input type="number" min="0" step="0.1" bind:value={travelDraft.milesTravelled} /></label>
          <label>Trip group
            <select bind:value={travelDraft.tripGroupId}>
              <option value="">Independent trip (no group)</option>
              {#each tripGroups as group (group.id)}
                <option value={group.id}>{group.description}</option>
              {/each}
            </select>
          </label>
        </div>
        {#if travelDraft.durationMinutes != null}
          <p class="duration">Calculated travel time: <strong>{Math.floor(travelDraft.durationMinutes / 60)}h {travelDraft.durationMinutes % 60}m</strong></p>
        {/if}
        <div class="actions">
          <button type="button" class="secondary" on:click={saveTravelDraft} disabled={savingTravel}>{savingTravel ? 'Saving…' : 'Save draft'}</button>
          <button type="button" on:click={confirmTravelEntry} disabled={savingTravel}>
            {savingTravel
              ? 'Saving…'
              : travelDraft.missingFields?.length
                ? 'Save details and check'
                : 'Confirm and record'}
          </button>
        </div>
        {#if travelDraft.missingFields?.length}
          <p class="muted small">After editing the highlighted fields, select <strong>Save details and check</strong>. The draft will be revalidated and recorded once all required details are complete.</p>
        {/if}
        <p class="muted small">Confirmation records this entry in your personal travel history. It does not approve any allowance or claim amount.</p>
      </section>
    {/if}

    <section class="card history-card">
      <div class="section-heading">
        <div><h2>Your travel entries</h2><p class="muted">Only your own entries are shown here.</p></div>
        <button class="secondary" type="button" on:click={loadTravelEntries}>Refresh</button>
      </div>
      {#if travelEntries.length}
        <div class="entry-list">
          {#each travelEntries as entry (entry.id)}
            <article class="entry-row">
              <div>
                <strong>{entry.travelDate || 'Date needed'}{entry.returnDate && entry.returnDate !== entry.travelDate ? ` – ${entry.returnDate}` : ''}</strong>
                <div>{entry.destination || 'Destination needed'} · {entry.departureTime || '—'} to {entry.returnTime || '—'}</div>
                {#if entry.tripGroupId && tripGroupName(entry.tripGroupId)}<div class="trip-group-label">Trip group: {tripGroupName(entry.tripGroupId)}</div>{/if}
                <span class="entry-status">{entry.status.replaceAll('_', ' ')}</span>
                {#if entry.durationMinutes != null}<span class="muted"> · {Math.floor(entry.durationMinutes / 60)}h {entry.durationMinutes % 60}m</span>{/if}
              </div>
              <button class="secondary" type="button" on:click={() => editTravelEntry(entry)}>{entry.status === 'recorded' ? 'Correct' : 'Review'}</button>
            </article>
          {/each}
        </div>
      {:else}
        <p class="muted">No travel entries yet. Start with a description above.</p>
      {/if}
    </section>

    <section class="grid">
      <article class="card">
        <h2>Your profile</h2>
        <p class="muted">Update the office, station, and contact details saved to your account.</p>
        <form on:submit|preventDefault={saveProfile}>
          <label>Office<input bind:value={office} required /></label>
          <label>Station<input bind:value={station} required /></label>
          <label>Contact information<input bind:value={contactInformation} /></label>
          <button type="submit" disabled={savingProfile}>{savingProfile ? 'Saving…' : 'Save profile'}</button>
        </form>
      </article>

      {#if user.role === 'administrator'}
        <article class="card">
          <h2>Register a department account</h2>
          <p class="muted">Only administrators can register accounts. Public self-registration is disabled. Choose a temporary password of at least 12 characters and share it securely with the account holder.</p>
          <form on:submit|preventDefault={createUser}>
            <label>Full name<input bind:value={newName} autocomplete="name" required /></label>
            <label>Department email<input bind:value={newEmail} type="email" autocomplete="email" required /></label>
            <label>Temporary password<input bind:value={newPassword} type="password" minlength="12" autocomplete="new-password" required /></label>
            <label>Role
              <select bind:value={newRole}>
                <option value="officer">Officer</option>
                <option value="supervisor">Supervisor</option>
                <option value="administrator">Administrator</option>
              </select>
            </label>
            <label>Office<input bind:value={newOffice} /></label>
            <label>Station<input bind:value={newStation} /></label>
            <label>Contact information<input bind:value={newContactInformation} /></label>
            {#if newRole === 'officer'}
              <label>Assigned supervisor
                <select bind:value={newSupervisorID}>
                  <option value="">Not assigned</option>
                  {#each users.filter((account) => account.role === 'supervisor' && account.isActive) as supervisor (supervisor.id)}
                    <option value={supervisor.id}>{supervisor.fullName} — {supervisor.email}</option>
                  {/each}
                </select>
              </label>
            {/if}
            <button type="submit" disabled={creatingUser}>{creatingUser ? 'Registering…' : 'Register account'}</button>
          </form>
        </article>
      {/if}
    </section>

    {#if user.role === 'administrator'}
      <section class="card users-card">
        <div class="section-heading">
          <div><h2>Registered users</h2><p class="muted">Accounts currently in the system.</p></div>
          <button class="secondary" on:click={loadUsers}>Refresh list</button>
        </div>
        {#if users.length}
          <div class="table-wrap">
            <table>
              <thead><tr><th>Name</th><th>Email</th><th>Role</th><th>Office</th><th>Station</th></tr></thead>
              <tbody>
                {#each users as account (account.id)}
                  <tr><td>{account.fullName}</td><td>{account.email}</td><td class="capitalize">{account.role}</td><td>{account.office || '—'}</td><td>{account.station || '—'}</td></tr>
                {/each}
              </tbody>
            </table>
          </div>
        {:else}
          <p class="muted">No accounts found.</p>
        {/if}
      </section>
    {/if}

    <section class="card next-card">
      <h2>Coming next</h2>
      <ul>
        <li>AI-assisted interpretation and clarification</li>
        <li>Voice input</li>
        <li>Claim periods and review workflows</li>
        <li>Google Sheets synchronization</li>
      </ul>
    </section>
  {:else}
    <section class="card login-card">
      <h2>Sign in</h2>
      <p class="muted">Sign in with an account created by your department administrator.</p>
      <form on:submit|preventDefault={login}>
        <label>Email<input bind:value={email} type="email" autocomplete="username" required /></label>
        <label>Password<input bind:value={password} type="password" autocomplete="current-password" required /></label>
        <button type="submit">Sign in</button>
      </form>
    </section>
  {/if}
</main>

<style>
  :global(body) { background: #f6f3fb; }
  main { width: min(1050px, 100%); margin: 0 auto; padding: 32px 24px 56px; }
  .topbar, .section-heading { display: flex; align-items: center; justify-content: space-between; gap: 20px; }
  .topbar { margin-bottom: 24px; }
  .eyebrow { margin: 0; color: #6750a4; font-weight: 700; letter-spacing: .08em; text-transform: uppercase; font-size: 12px; }
  h1 { margin: 6px 0 0; font-size: clamp(26px, 5vw, 36px); }
  h2 { margin: 0 0 8px; font-size: 21px; }
  .card { border-radius: 22px; background: #fff; padding: 24px; box-shadow: 0 4px 20px rgb(74 67 88 / 7%); }
  .welcome { display: flex; align-items: center; justify-content: space-between; gap: 28px; margin-bottom: 20px; }
  .welcome h2 { margin: 7px 0 10px; font-size: 25px; }
  .muted { color: #625e68; line-height: 1.5; }
  .welcome .muted { max-width: 430px; margin: 0; }
  .role { display: inline-block; border-radius: 999px; background: #e8def8; padding: 6px 12px; text-transform: capitalize; }
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 340px), 1fr)); gap: 20px; align-items: start; }
  form { display: grid; gap: 14px; margin-top: 20px; }
  label { display: grid; gap: 6px; color: #49454f; font-size: 14px; }
  input, select, textarea { width: 100%; border: 1px solid #79747e; border-radius: 10px; padding: 12px; background: #fff; color: inherit; }
  textarea { resize: vertical; }
  button { justify-self: start; border: 0; border-radius: 999px; padding: 12px 20px; background: #6750a4; color: white; font-weight: 700; cursor: pointer; }
  button:disabled { opacity: .65; cursor: not-allowed; }
  button.secondary { background: #eee8f7; color: #3b3151; }
  .login-card { width: min(460px, 100%); margin: 8vh auto; padding: 32px; }
  .users-card, .next-card, .travel-card, .travel-editor, .history-card { margin-top: 20px; }
  .travel-card form { max-width: 760px; }
  .new-group { margin-top: 20px; border-top: 1px solid #eeeaf2; padding-top: 16px; }
  .new-group summary { color: #4a3e62; font-weight: 650; cursor: pointer; }
  .new-group form { max-width: 480px; }
  .trip-group-label { color: #4a3e62; font-size: 13px; }
  .travel-card form label { font-weight: 600; }
  .section-heading h2 { margin: 0 0 5px; }
  .section-heading .muted { margin: 0; }
  .travel-editor blockquote { margin: 20px 0; border-left: 3px solid #c8b7e7; padding: 8px 14px; color: #625e68; }
  .travel-fields { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 220px), 1fr)); gap: 14px; margin-top: 20px; }
  .travel-fields .optional { color: #77727d; font-weight: 400; font-size: 12px; }
  .needs-input { border-color: #b3261e; background: #fff8f7; }
  .clarification { padding: 12px 14px; border-radius: 10px; color: #7d271d; background: #fff0ed; }
  .duration { color: #3b3151; }
  .actions { display: flex; flex-wrap: wrap; gap: 12px; margin-top: 20px; }
  .small { font-size: 13px; }
  .entry-list { margin-top: 12px; }
  .entry-row { display: flex; justify-content: space-between; align-items: center; gap: 20px; padding: 16px 0; border-bottom: 1px solid #eeeaf2; }
  .entry-row:last-child { border-bottom: 0; }
  .entry-row > div > div { margin: 5px 0; }
  .entry-status { display: inline-block; padding: 4px 9px; border-radius: 999px; background: #eee8f7; color: #3b3151; font-size: 12px; text-transform: capitalize; }
  .users-card h2, .next-card h2 { margin-bottom: 5px; }
  .users-card .muted { margin: 0; }
  .table-wrap { overflow-x: auto; margin-top: 18px; }
  table { width: 100%; border-collapse: collapse; text-align: left; }
  th, td { padding: 12px 10px; border-bottom: 1px solid #eeeaf2; white-space: nowrap; }
  th { color: #625e68; font-size: 13px; }
  .capitalize { text-transform: capitalize; }
  .next-card ul { margin-bottom: 0; padding-left: 22px; line-height: 1.8; }
  .success, .error { border-radius: 12px; padding: 12px 16px; }
  .success { color: #155e35; background: #e5f4e9; }
  .error { color: #9c2520; background: #fcebea; }
  @media (max-width: 600px) {
    main { padding: 22px 16px 40px; }
    .card { padding: 20px; }
    .welcome { align-items: flex-start; flex-direction: column; gap: 14px; }
    .topbar { align-items: flex-start; }
    .entry-row { align-items: flex-start; flex-direction: column; gap: 12px; }
    .section-heading { align-items: flex-start; }
  }
</style>
