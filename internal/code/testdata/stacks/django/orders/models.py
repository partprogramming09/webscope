from django.db import models


class Order(models.Model):
    customer_id = models.IntegerField()
    status = models.CharField(max_length=32)

    class Meta:
        db_table = 'orders'


class OrderItem(models.Model):
    order_id = models.IntegerField()
    qty = models.IntegerField()
