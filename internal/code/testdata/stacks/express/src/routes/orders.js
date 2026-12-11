const express = require('express');
const ordersService = require('../services/orders.service');
const itemsRouter = require('./items');

const router = express.Router();

router.get('/', ordersService.list);
router.post('/', ordersService.create);
router.route('/:id').get(ordersService.show).delete(ordersService.remove);
router.use('/:orderId/items', itemsRouter);

module.exports = router;
