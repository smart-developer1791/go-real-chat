// ========================================================================
// Go Real Chat – Frontend logic
// ========================================================================

// DOM references
const messagesContainer = document.getElementById("messages");
const typingLine = document.getElementById("typingLine");
const msgInput = document.getElementById("msgInput");
const sendBtn = document.getElementById("sendBtn");

// Modal
const nameModal = document.getElementById("nameModal");
const nameInput = document.getElementById("nameInput");
const nameBtn = document.getElementById("nameBtn");

// User state
let userName = "";
let userColor = "";
let ws = null;

let typing = false;
let lastTypingTime = 0;
const TYPING_TIMEOUT = 2000;

let usersTyping = new Set();

// Rate limit
const MAX_MESSAGES = 5;
const WINDOW_DURATION = 5000;
let messageTimestamps = [];

// Utilities ---------------------------------------------------------------

function getColorForUser(name) {
  let hash = 0;
  for (let i = 0; i < name.length; i++) {
    hash = name.charCodeAt(i) + ((hash << 5) - hash);
  }
  const colors = ["#ef4444","#f97316","#f59e0b","#10b981","#06b6d4","#3b82f6","#7c3aed","#ec4899"];
  return colors[Math.abs(hash) % colors.length];
}

function escapeHtml(text) {
  const div = document.createElement("div");
  div.textContent = text;
  return div.innerHTML;
}

// Username entry ----------------------------------------------------------

nameBtn.addEventListener("click", () => {
  const name = nameInput.value.trim();
  if (!name) return;

  userName = name;
  userColor = getColorForUser(name);

  nameModal.style.display = "none";

  const proto = location.protocol === "https:" ? "wss" : "ws";
  ws = new WebSocket(`${proto}://${location.host}/ws`);

  ws.addEventListener("open", () => {
    ws.send(JSON.stringify({ type: "join", user: userName }));
  });

  ws.addEventListener("message", handleMessage);
});

// WebSocket message handler ----------------------------------------------

function handleMessage(event) {
  const msg = JSON.parse(event.data);

  switch (msg.type) {
    case "assign":
      userColor = msg.color;
      break;

    case "message":
      renderMessage(msg.user, msg.text, msg.color);
      break;

    case "system":
      renderSystem(msg.text);
      break;

    case "typing":
      if (msg.user === userName) return;
      if (msg.typing) usersTyping.add(msg.user);
      else usersTyping.delete(msg.user);
      updateTypingLine();
      break;
  }
}

// Rendering ---------------------------------------------------------------

function renderSystem(text) {
  const div = document.createElement("div");
  div.className = "text-gray-500 text-sm italic fade-in";
  div.textContent = text;
  messagesContainer.appendChild(div);
  messagesContainer.scrollTop = messagesContainer.scrollHeight;
}

function renderMessage(user, text, color) {
  const wrapper = document.createElement("div");
  const isMe = user === userName;

  wrapper.className = `fade-in flex ${isMe ? "justify-end" : "justify-start"}`;

  wrapper.innerHTML = `
    <div class="px-3 py-2 rounded-lg shadow-sm max-w-[80%]"
         style="background: ${isMe ? "#e0e7ff" : "#f3f4f6"}">
      <span class="font-semibold mr-2" style="color:${color}">
        ${escapeHtml(user)}:
      </span>
      ${escapeHtml(text)}
    </div>
  `;

  messagesContainer.appendChild(wrapper);
  messagesContainer.scrollTop = messagesContainer.scrollHeight;
}

// Typing -----------------------------------------------------------------

function sendTyping(state) {
  ws.send(JSON.stringify({ type: "typing", typing: state }));
}

msgInput.addEventListener("input", () => {
  const isTyping = msgInput.value.length > 0;
  if (typing !== isTyping) {
    typing = isTyping;
    sendTyping(typing);
  }
  lastTypingTime = Date.now();
});

setInterval(() => {
  if (typing && Date.now() - lastTypingTime > TYPING_TIMEOUT) {
    typing = false;
    sendTyping(false);
  }
}, 300);

function updateTypingLine() {
  const list = [...usersTyping];
  if (list.length === 0) {
    typingLine.innerHTML = "";
    return;
  }

  const name = list[0];
  const count = list.length;

  const dotColor = getColorForUser(name);

  let text = "";
  if (count === 1) text = `${name} is typing…`;
  else if (count === 2) text = `${list[0]} and ${list[1]} are typing…`;
  else text = `${list[0]} and ${count - 1} others are typing…`;

  typingLine.innerHTML = `
    <span class="inline-flex items-center">
      <span class="typing-dot mr-1" style="
        background:${dotColor};
        width:6px;height:6px;border-radius:50%;display:inline-block;">
      </span>
      ${escapeHtml(text)}
    </span>`;
}

// Sending messages --------------------------------------------------------

function sendMessage() {
  const text = msgInput.value.trim();
  if (!text) return;

  const now = Date.now();
  messageTimestamps = messageTimestamps.filter(ts => now - ts < WINDOW_DURATION);

  if (messageTimestamps.length >= MAX_MESSAGES) {
    alert("You're sending messages too fast!");
    return;
  }
  messageTimestamps.push(now);

  ws.send(JSON.stringify({ type: "message", text }));

  typing = false;
  sendTyping(false);

  msgInput.value = "";
}

sendBtn.addEventListener("click", sendMessage);
msgInput.addEventListener("keydown", (e) => {
  if (e.key === "Enter") {
    e.preventDefault();
    sendMessage();
  }
});
