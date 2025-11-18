# Go Real Chat

![Go](https://img.shields.io/badge/go-latest-blue)
![GorillaWebSocket](https://img.shields.io/badge/gorilla--websocket-latest-orange)
![TailwindCSS](https://img.shields.io/badge/tailwindcss-3.4.17-brightgreen)
![Render](https://img.shields.io/badge/render-deployed-blue)

A minimal, production-ready **real-time WebSocket chat** written in Go.  
Designed for simplicity, learning, and smooth deployment with interactive frontend features.

---

## Features

- Real-time chat with **WebSocket bidirectional communication**  
- **Typing indicators** to show who is actively writing  
- Assigns each user a **unique color** for better message distinction  
- Rate-limited per-user to prevent accidental spamming  
- Graceful **join / leave notifications**  
- In-memory client storage for simplicity (ideal for demos / portfolio)  
- Clean **HTML + TailwindCSS frontend**, fully responsive and mobile-friendly  
- Serves all static assets (`index.html`, `script.js`, CSS) from `/static`  
- Deployable on **Render.com** without a `go.mod` in the repo  

---

## Tech Stack

- **Go** – backend language, handles WebSocket server and routing  
- **Gorilla WebSocket** – robust WebSocket implementation  
- **Tailwind CSS** – frontend styling, responsive layout  
- **In-memory map** – temporary storage of connected clients  

---

## Deployment on Render.com

This chat app is optimized for **Render.com deployment**:

- `render.yaml` is configured for automatic builds  
- Dynamic ports are handled via the `PORT` environment variable  
- Static assets are served directly from the `/static` folder  
- Simply push your repo and let Render handle the rest  

---

## Usage

1. Open the deployed app URL  
2. Enter your name in the modal popup  
3. Start sending messages in real-time  
4. Observe typing indicators when others are typing  
5. Colors are automatically assigned per user  
6. Messages are rate-limited to prevent spamming  

Enjoy a fully interactive WebSocket chat experience, ready to showcase in your portfolio!
