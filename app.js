const API = "http://localhost:8080";
const DEVICE_ID = window.DEVICE_ID || "unknown-device";
const LOCAL_KEY = `gosync_inventory_${DEVICE_ID}`;
const PENDING_KEY = `gosync_pending_${DEVICE_ID}`;

const inventoryEl = document.getElementById("inventory");
const messageEl = document.getElementById("message");
const statusEl = document.getElementById("status");

function showMessage(text, error = false) {
  messageEl.textContent = text;
  messageEl.style.color = error ? "#b91c1c" : "#166534";
}

function loadLocal() {
  try {
    return JSON.parse(localStorage.getItem(LOCAL_KEY)) || [];
  } catch {
    return [];
  }
}

function saveLocal(items) {
  localStorage.setItem(LOCAL_KEY, JSON.stringify(items));
}

function loadPending() {
  try {
    return JSON.parse(localStorage.getItem(PENDING_KEY)) || [];
  } catch {
    return [];
  }
}

function savePending(items) {
  localStorage.setItem(PENDING_KEY, JSON.stringify(items));
}

function render(items = loadLocal()) {
  if (!items.length) {
    inventoryEl.innerHTML = "<p>No inventory found.</p>";
    return;
  }

  inventoryEl.innerHTML = items.map(p => `
    <div class="product">
      <div class="product-grid">
        <strong>${escapeHtml(p.name)} (${escapeHtml(p.id)})</strong>
        <span>Qty: ${p.quantity}</span>
        <span>Price: $${Number(p.price).toFixed(2)}</span>
        <span>v${p.version || 1}</span>
      </div>
      <div class="actions">
        <button onclick="changeQuantity('${p.id}', -1)">Sell 1</button>
        <button onclick="changeQuantity('${p.id}', 1)">Add 1</button>
        <button class="delete" onclick="deleteProduct('${p.id}')">Delete</button>
      </div>
    </div>
  `).join("");
}

function escapeHtml(value) {
  return String(value).replace(/[&<>"']/g, c => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#039;"
  }[c]));
}

function markPending(product) {
  const pending = loadPending();
  const index = pending.findIndex(p => p.id === product.id);
  if (index >= 0) pending[index] = product;
  else pending.push(product);
  savePending(pending);
}

async function checkServer() {
  try {
    const response = await fetch(`${API}/health`);
    if (!response.ok) throw new Error();
    statusEl.textContent = "Server Online";
  } catch {
    statusEl.textContent = "Offline - Local Mode";
  }
}

async function refreshFromServer() {
  try {
    const response = await fetch(`${API}/inventory`);
    if (!response.ok) throw new Error("Server request failed");
    const items = await response.json();
    saveLocal(items);
    render(items);
    statusEl.textContent = "Server Online";
    showMessage("Inventory refreshed from server.");
  } catch (error) {
    render();
    statusEl.textContent = "Offline - Local Mode";
    showMessage("Server unavailable. Showing local inventory.", true);
  }
}

async function syncNow() {
  const pending = loadPending();
  const local = loadLocal();

  try {
    const response = await fetch(`${API}/sync`, {
      method: "POST",
      headers: {"Content-Type": "application/json"},
      body: JSON.stringify({
        device_id: DEVICE_ID,
        products: pending.length ? pending : local
      })
    });

    if (!response.ok) throw new Error("Synchronization failed");

    const result = await response.json();
    saveLocal(result.products);
    savePending([]);
    render(result.products);
    statusEl.textContent = "Server Online";
    showMessage(`${result.message} Device: ${DEVICE_ID}`);
  } catch (error) {
    statusEl.textContent = "Offline - Local Mode";
    showMessage("Sync failed. Changes remain saved locally.", true);
  }
}

document.getElementById("productForm").addEventListener("submit", event => {
  event.preventDefault();

  const product = {
    id: document.getElementById("productId").value.trim(),
    name: document.getElementById("productName").value.trim(),
    quantity: Number(document.getElementById("quantity").value),
    price: Number(document.getElementById("price").value),
    version: 1,
    updated_at: new Date().toISOString(),
    device_id: DEVICE_ID
  };

  const items = loadLocal();
  if (items.some(p => p.id === product.id)) {
    showMessage("That product ID already exists.", true);
    return;
  }

  items.push(product);
  saveLocal(items);
  markPending(product);
  render(items);
  event.target.reset();
  showMessage("Product saved locally. Click Sync Now to send it to the server.");
});

window.changeQuantity = function(id, amount) {
  const items = loadLocal();
  const product = items.find(p => p.id === id);
  if (!product) return;

  product.quantity = Math.max(0, product.quantity + amount);
  product.updated_at = new Date().toISOString();
  product.device_id = DEVICE_ID;

  saveLocal(items);
  markPending(product);
  render(items);
  showMessage(`Local change saved for ${product.name}.`);
};

window.deleteProduct = function(id) {
  const items = loadLocal().filter(p => p.id !== id);
  saveLocal(items);

  const pending = loadPending().filter(p => p.id !== id);
  savePending(pending);

  render(items);
  showMessage("Product removed from this device. Use server API for permanent deletion.");
};

document.getElementById("refreshBtn").addEventListener("click", refreshFromServer);
document.getElementById("syncBtn").addEventListener("click", syncNow);

render();
checkServer();
