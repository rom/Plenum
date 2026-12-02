import './app.css';
import { mount } from 'svelte';
import App from './App.svelte';

if (localStorage.getItem('plenum.reduceMotion') === '1') document.documentElement.classList.add('reduce-motion');

mount(App, { target: document.getElementById('app')! });
