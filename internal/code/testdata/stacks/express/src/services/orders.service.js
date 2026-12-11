const db = require('knex')();

exports.list = () => db('orders').select('*');
exports.create = (req) => db('orders').insert({ status: req.body.status });
exports.show = (req) => db('orders').where({ id: req.params.id }).first();
exports.remove = (req) => db('orders').where({ id: req.params.id }).del();
