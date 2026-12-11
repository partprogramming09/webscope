const express = require('express');
const ordersRouter = require('./routes/orders');

const app = express();
app.use('/api/orders', ordersRouter);

module.exports = app;
