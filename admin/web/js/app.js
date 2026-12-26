function toggleDrawer() {
  document.getElementById('drawer').classList.toggle('open');
  document.getElementById('overlay').classList.toggle('open');
}
function toast(msg) {
  const t = document.getElementById('toast');
  t.textContent = msg;
  t.classList.add('show');
  setTimeout(() => t.classList.remove('show'), 2500);
}
async function loadUsers() {
  const res = await fetch('/api/users');
  if (res.status === 401) { location.href = '/login'; return; }
  const users = await res.json();
  const tbody = document.querySelector('#userTable tbody');
  tbody.innerHTML = '';
  users.forEach(u => {
    const tr = document.createElement('tr');
    tr.innerHTML = `
      <td>${u.id}</td>
      <td>${u.login}</td>
      <td>${u.name || '-'}</td>
      <td><span class="badge ${u.active ? 'active' : 'inactive'}">${u.active ? 'Aktif' : 'Nonaktif'}</span></td>
      <td>
        <button class="btn secondary" style="min-height:36px;padding:0 8px;font-size:13px" onclick="resetPwd(${u.id})">Reset Pwd</button>
        <button class="btn ${u.active ? 'danger' : 'secondary'}" style="min-height:36px;padding:0 8px;font-size:13px" onclick="toggleActive(${u.id}, ${!u.active})">${u.active ? 'Nonaktifkan' : 'Aktifkan'}</button>
      </td>`;
    tbody.appendChild(tr);
  });
}
async function createUser() {
  const login = document.getElementById('newLogin').value.trim();
  const name = document.getElementById('newName').value.trim();
  const password = document.getElementById('newPassword').value;
  if (!login || !password) { toast('Login dan password wajib'); return; }
  const res = await fetch('/api/users', {
    method: 'POST',
    headers: {'Content-Type':'application/json'},
    body: JSON.stringify({login, name, password})
  });
  if (res.ok) { toast('User dibuat'); loadUsers(); }
  else { const e = await res.text(); toast('Gagal: ' + e); }
}
async function resetPwd(id) {
  const pwd = prompt('Password baru:');
  if (!pwd) return;
  const res = await fetch('/api/users/' + id + '/password', {
    method: 'POST',
    headers: {'Content-Type':'application/json'},
    body: JSON.stringify({password: pwd})
  });
  if (res.ok) toast('Password direset'); else toast('Gagal reset');
}
async function toggleActive(id, active) {
  const res = await fetch('/api/users/' + id + '/active', {
    method: 'POST',
    headers: {'Content-Type':'application/json'},
    body: JSON.stringify({active})
  });
  if (res.ok) { toast('Status diubah'); loadUsers(); } else toast('Gagal');
}
async function logout() {
  await fetch('/api/logout', {method:'POST'});
  location.href = '/login';
}
loadUsers();
